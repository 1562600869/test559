package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Question struct {
	ID          int      `json:"id"`
	Type        string   `json:"type"`
	Content     string   `json:"content"`
	ImageURL    string   `json:"image_url"`
	Options     []string `json:"options"`
	Answer      string   `json:"answer"`
	Category    string   `json:"category"`
	Difficulty  string   `json:"difficulty"`
	TimeLimit   int      `json:"time_limit"`
}

type Room struct {
	Code               string
	HostID             string
	Players            map[string]*Player
	Questions          []Question
	CurrentQIdx        int
	Status             string
	StartTime          time.Time
	QuestionStartTime  time.Time
	QuestionTimer      *time.Timer
	Mu                 sync.Mutex
}

type Player struct {
	ID         string
	Name       string
	Score      int
	Answers    []PlayerAnswer
	Connected  bool
}

type PlayerAnswer struct {
	QuestionIdx int
	Answer      string
	Timestamp   time.Time
	IsCorrect   bool
	TimeUsed    float64
}

type SSEClient struct {
	RoomCode string
	PlayerID string
	Chan     chan string
}

var (
	db        *sql.DB
	rooms     = make(map[string]*Room)
	clients   = make(map[string]*SSEClient)
	roomsMu   sync.RWMutex
	clientsMu sync.RWMutex
)

func initDB() error {
	var err error
	db, err = sql.Open("sqlite3", "./quiz.db")
	if err != nil {
		return err
	}

	createTables := `
	CREATE TABLE IF NOT EXISTS questions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		type TEXT NOT NULL,
		content TEXT NOT NULL,
		image_url TEXT,
		options TEXT,
		answer TEXT NOT NULL,
		category TEXT,
		difficulty TEXT,
		time_limit INTEGER DEFAULT 30
	);

	CREATE TABLE IF NOT EXISTS quiz_records (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		room_code TEXT,
		player_name TEXT,
		score INTEGER,
		questions TEXT,
		answers TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS session_stats (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		room_code TEXT,
		player_id TEXT,
		consecutive_correct INTEGER DEFAULT 0
	);
	`
	_, err = db.Exec(createTables)
	return err
}

func generateRoomCode() string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	code := make([]byte, 6)
	for i := range code {
		code[i] = chars[rand.Intn(len(chars))]
	}
	return string(code)
}

func enableCORS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func respondJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

func getQuestions(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method == "OPTIONS" {
		return
	}

	rows, err := db.Query("SELECT id, type, content, image_url, options, answer, category, difficulty, time_limit FROM questions ORDER BY id DESC")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	var questions []Question
	for rows.Next() {
		var q Question
		var optionsStr string
		err := rows.Scan(&q.ID, &q.Type, &q.Content, &q.ImageURL, &optionsStr, &q.Answer, &q.Category, &q.Difficulty, &q.TimeLimit)
		if err != nil {
			continue
		}
		if optionsStr != "" {
			q.Options = strings.Split(optionsStr, "||")
		}
		questions = append(questions, q)
	}
	respondJSON(w, questions)
}

func addQuestion(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method == "OPTIONS" {
		return
	}

	var q Question
	json.NewDecoder(r.Body).Decode(&q)

	optionsStr := strings.Join(q.Options, "||")
	result, err := db.Exec(`INSERT INTO questions (type, content, image_url, options, answer, category, difficulty, time_limit) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		q.Type, q.Content, q.ImageURL, optionsStr, q.Answer, q.Category, q.Difficulty, q.TimeLimit)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	id, _ := result.LastInsertId()
	q.ID = int(id)
	respondJSON(w, q)
}

func deleteQuestion(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method == "OPTIONS" {
		return
	}

	id := r.URL.Path[len("/api/questions/"):]
	db.Exec("DELETE FROM questions WHERE id = ?", id)
	respondJSON(w, map[string]string{"status": "success"})
}

func createRoom(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method == "OPTIONS" {
		return
	}

	var data struct {
		HostName    string `json:"host_name"`
		QuestionIDs []int  `json:"question_ids"`
	}
	json.NewDecoder(r.Body).Decode(&data)

	code := generateRoomCode()
	hostID := fmt.Sprintf("%s_host", code)

	var questions []Question
	if len(data.QuestionIDs) > 0 {
		for _, qid := range data.QuestionIDs {
			var q Question
			var optionsStr string
			err := db.QueryRow("SELECT id, type, content, image_url, options, answer, category, difficulty, time_limit FROM questions WHERE id = ?", qid).Scan(
				&q.ID, &q.Type, &q.Content, &q.ImageURL, &optionsStr, &q.Answer, &q.Category, &q.Difficulty, &q.TimeLimit)
			if err == nil {
				if optionsStr != "" {
					q.Options = strings.Split(optionsStr, "||")
				}
				questions = append(questions, q)
			}
		}
	}

	if len(questions) == 0 {
		rows, _ := db.Query("SELECT id, type, content, image_url, options, answer, category, difficulty, time_limit FROM questions ORDER BY RANDOM() LIMIT 10")
		for rows.Next() {
			var q Question
			var optionsStr string
			rows.Scan(&q.ID, &q.Type, &q.Content, &q.ImageURL, &optionsStr, &q.Answer, &q.Category, &q.Difficulty, &q.TimeLimit)
			if optionsStr != "" {
				q.Options = strings.Split(optionsStr, "||")
			}
			questions = append(questions, q)
		}
		rows.Close()
	}

	room := &Room{
		Code:      code,
		HostID:    hostID,
		Players:   make(map[string]*Player),
		Questions: questions,
		Status:    "waiting",
	}
	room.Players[hostID] = &Player{ID: hostID, Name: data.HostName, Connected: true}

	roomsMu.Lock()
	rooms[code] = room
	roomsMu.Unlock()

	respondJSON(w, map[string]interface{}{"room_code": code, "host_id": hostID, "questions": questions})
}

func joinRoom(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method == "OPTIONS" {
		return
	}

	var data struct {
		RoomCode string `json:"room_code"`
		Name     string `json:"name"`
	}
	json.NewDecoder(r.Body).Decode(&data)

	roomsMu.Lock()
	room, exists := rooms[data.RoomCode]
	roomsMu.Unlock()

	if !exists {
		http.Error(w, "房间不存在", 404)
		return
	}

	if len(room.Players) >= 10 {
		http.Error(w, "房间已满", 400)
		return
	}

	playerID := fmt.Sprintf("%s_%d", data.RoomCode, time.Now().UnixNano())
	room.Mu.Lock()
	room.Players[playerID] = &Player{ID: playerID, Name: data.Name, Connected: true}
	room.Mu.Unlock()

	db.Exec("INSERT INTO session_stats (room_code, player_id, consecutive_correct) VALUES (?, ?, 0)", data.RoomCode, playerID)

	broadcastToRoom(data.RoomCode, map[string]interface{}{
		"type":    "player_joined",
		"players": getPlayersList(room),
	})

	respondJSON(w, map[string]interface{}{"player_id": playerID, "room_code": data.RoomCode})
}

func getPlayersList(room *Room) []map[string]interface{} {
	players := []map[string]interface{}{}
	for _, p := range room.Players {
		var streak int
		db.QueryRow("SELECT consecutive_correct FROM session_stats WHERE room_code = ? AND player_id = ?", room.Code, p.ID).Scan(&streak)
		
		players = append(players, map[string]interface{}{
			"id":     p.ID,
			"name":   p.Name,
			"score":  p.Score,
			"streak": streak,
		})
	}
	return players
}

func startQuiz(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method == "OPTIONS" {
		return
	}

	code := r.URL.Path[len("/api/start/"):]
	roomsMu.RLock()
	room, exists := rooms[code]
	roomsMu.RUnlock()

	if !exists {
		http.Error(w, "房间不存在", 404)
		return
	}

	room.Mu.Lock()
	room.Status = "playing"
	room.CurrentQIdx = 0
	room.StartTime = time.Now()
	room.QuestionStartTime = time.Now()
	
	for playerID := range room.Players {
		db.Exec("UPDATE session_stats SET consecutive_correct = 0 WHERE room_code = ? AND player_id = ?", code, playerID)
	}
	
	q := room.Questions[0]
	questionDuration := time.Duration(q.TimeLimit) * time.Second
	
	room.QuestionTimer = time.AfterFunc(questionDuration, func() {
		broadcastToRoom(code, map[string]interface{}{
			"type":        "time_up",
			"leaderboard": getLeaderboard(room),
		})
	})
	
	room.Mu.Unlock()

	broadcastToRoom(code, map[string]interface{}{
		"type":         "quiz_started",
		"question":     q,
		"question_idx": 0,
		"total":        len(room.Questions),
	})

	respondJSON(w, map[string]string{"status": "success"})
}

func nextQuestion(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method == "OPTIONS" {
		return
	}

	code := r.URL.Path[len("/api/next/"):]
	roomsMu.RLock()
	room, exists := rooms[code]
	roomsMu.RUnlock()

	if !exists {
		http.Error(w, "房间不存在", 404)
		return
	}

	room.Mu.Lock()
	if room.QuestionTimer != nil {
		room.QuestionTimer.Stop()
	}

	if room.CurrentQIdx < len(room.Questions)-1 {
		room.CurrentQIdx++
		q := room.Questions[room.CurrentQIdx]
		room.QuestionStartTime = time.Now()
		
		questionDuration := time.Duration(q.TimeLimit) * time.Second
		room.QuestionTimer = time.AfterFunc(questionDuration, func() {
			broadcastToRoom(code, map[string]interface{}{
				"type":        "time_up",
				"leaderboard": getLeaderboard(room),
			})
		})
		
		room.Mu.Unlock()

		broadcastToRoom(code, map[string]interface{}{
			"type":         "new_question",
			"question":     q,
			"question_idx": room.CurrentQIdx,
			"total":        len(room.Questions),
		})
	} else {
		room.Status = "finished"
		room.Mu.Unlock()

		saveQuizRecord(room)
		
		db.Exec("DELETE FROM session_stats WHERE room_code = ?", code)

		broadcastToRoom(code, map[string]interface{}{
			"type":        "quiz_finished",
			"leaderboard": getLeaderboard(room),
		})
	}

	respondJSON(w, map[string]string{"status": "success"})
}

func submitAnswer(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method == "OPTIONS" {
		return
	}

	var data struct {
		RoomCode    string `json:"room_code"`
		PlayerID    string `json:"player_id"`
		Answer      string `json:"answer"`
		QuestionIdx int    `json:"question_idx"`
	}
	json.NewDecoder(r.Body).Decode(&data)

	roomsMu.RLock()
	room, exists := rooms[data.RoomCode]
	roomsMu.RUnlock()

	if !exists {
		http.Error(w, "房间不存在", 404)
		return
	}

	room.Mu.Lock()
	timeUsed := time.Now().Sub(room.QuestionStartTime).Seconds()
	q := room.Questions[data.QuestionIdx]
	room.Mu.Unlock()

	isCorrect := strings.ToLower(data.Answer) == strings.ToLower(q.Answer)

	room.Mu.Lock()
	player := room.Players[data.PlayerID]
	var currentStreak int
	if player != nil {
		player.Answers = append(player.Answers, PlayerAnswer{
			QuestionIdx: data.QuestionIdx,
			Answer:      data.Answer,
			Timestamp:   time.Now(),
			IsCorrect:   isCorrect,
			TimeUsed:    timeUsed,
		})

		db.QueryRow("SELECT consecutive_correct FROM session_stats WHERE room_code = ? AND player_id = ?", data.RoomCode, data.PlayerID).Scan(&currentStreak)

		if isCorrect {
			currentStreak++
			baseScore := 100
			timeBonus := int((float64(q.TimeLimit) - timeUsed) * 10)
			score := baseScore + timeBonus

			if currentStreak >= 3 {
				score = int(float64(score) * 1.5)
			}

			player.Score += score
		} else {
			currentStreak = 0
		}

		db.Exec("UPDATE session_stats SET consecutive_correct = ? WHERE room_code = ? AND player_id = ?", currentStreak, data.RoomCode, data.PlayerID)
	}
	room.Mu.Unlock()

	respondJSON(w, map[string]interface{}{"correct": isCorrect, "score": player.Score, "streak": currentStreak})
}

func getQuestionStats(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	if r.Method == "OPTIONS" {
		return
	}

	parts := strings.Split(r.URL.Path[len("/api/stats/"):], "/")
	if len(parts) < 2 {
		http.Error(w, "Invalid request", 400)
		return
	}
	code := parts[0]
	qIdx, _ := strconv.Atoi(parts[1])

	roomsMu.RLock()
	room, exists := rooms[code]
	roomsMu.RUnlock()

	if !exists {
		http.Error(w, "房间不存在", 404)
		return
	}

	q := room.Questions[qIdx]
	optionCounts := make(map[string]int)
	correctCount := 0
	total := 0

	for _, player := range room.Players {
		for _, ans := range player.Answers {
			if ans.QuestionIdx == qIdx {
				total++
				if q.Type == "multi" || q.Type == "single" {
					optionCounts[ans.Answer]++
				}
				if ans.IsCorrect {
					correctCount++
				}
			}
		}
	}

	accuracy := 0.0
	if total > 0 {
		accuracy = float64(correctCount) / float64(total) * 100
	}

	respondJSON(w, map[string]interface{}{
		"option_counts":  optionCounts,
		"correct_count":  correctCount,
		"total":          total,
		"accuracy":       accuracy,
		"correct_answer": q.Answer,
	})
}

func getLeaderboard(room *Room) []map[string]interface{} {
	players := []map[string]interface{}{}
	for _, p := range room.Players {
		var streak int
		db.QueryRow("SELECT consecutive_correct FROM session_stats WHERE room_code = ? AND player_id = ?", room.Code, p.ID).Scan(&streak)
		
		players = append(players, map[string]interface{}{
			"name":   p.Name,
			"score":  p.Score,
			"streak": streak,
		})
	}
	for i := 0; i < len(players); i++ {
		for j := i + 1; j < len(players); j++ {
			if players[i]["score"].(int) < players[j]["score"].(int) {
				players[i], players[j] = players[j], players[i]
			}
		}
	}
	return players
}

func broadcastToRoom(roomCode string, data map[string]interface{}) {
	msg, _ := json.Marshal(data)
	clientsMu.RLock()
	defer clientsMu.RUnlock()

	for _, client := range clients {
		if client.RoomCode == roomCode {
			select {
			case client.Chan <- string(msg):
			default:
			}
		}
	}
}

func sseHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	roomCode := r.URL.Query().Get("room")
	playerID := r.URL.Query().Get("player")

	ch := make(chan string, 10)
	clientID := fmt.Sprintf("%s_%d", roomCode, time.Now().UnixNano())
	
	clientsMu.Lock()
	clients[clientID] = &SSEClient{RoomCode: roomCode, PlayerID: playerID, Chan: ch}
	clientsMu.Unlock()

	defer func() {
		clientsMu.Lock()
		delete(clients, clientID)
		clientsMu.Unlock()
		close(ch)
	}()

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", 500)
		return
	}

	for msg := range ch {
		fmt.Fprintf(w, "data: %s\n\n", msg)
		flusher.Flush()
	}
}

func saveQuizRecord(room *Room) {
	questionsJSON, _ := json.Marshal(room.Questions)
	playersJSON, _ := json.Marshal(room.Players)

	for _, player := range room.Players {
		db.Exec(`INSERT INTO quiz_records (room_code, player_name, score, questions, answers) VALUES (?, ?, ?, ?, ?)`,
			room.Code, player.Name, player.Score, string(questionsJSON), string(playersJSON))
	}
}

func getQuizRecords(w http.ResponseWriter, r *http.Request) {
	enableCORS(w, r)
	rows, err := db.Query("SELECT id, room_code, player_name, score, questions, answers, created_at FROM quiz_records ORDER BY created_at DESC LIMIT 20")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()

	var records []map[string]interface{}
	for rows.Next() {
		var id int
		var roomCode, playerName, questions, answers, createdAt string
		var score int
		rows.Scan(&id, &roomCode, &playerName, &score, &questions, &answers, &createdAt)
		records = append(records, map[string]interface{}{
			"id": id, "room_code": roomCode, "player_name": playerName,
			"score": score, "questions": questions, "answers": answers, "created_at": createdAt,
		})
	}
	respondJSON(w, records)
}

func main() {
	rand.Seed(time.Now().UnixNano())

	if err := initDB(); err != nil {
		panic(err)
	}
	defer db.Close()

	http.HandleFunc("/api/questions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			getQuestions(w, r)
		} else if r.Method == "POST" {
			addQuestion(w, r)
		}
	})
	http.HandleFunc("/api/questions/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			deleteQuestion(w, r)
		}
	})
	http.HandleFunc("/api/rooms", createRoom)
	http.HandleFunc("/api/join", joinRoom)
	http.HandleFunc("/api/start/", startQuiz)
	http.HandleFunc("/api/next/", nextQuestion)
	http.HandleFunc("/api/answer", submitAnswer)
	http.HandleFunc("/api/stats/", getQuestionStats)
	http.HandleFunc("/api/records", getQuizRecords)
	http.HandleFunc("/api/sse", sseHandler)

	http.Handle("/", http.FileServer(http.Dir("./static")))

	fmt.Println("服务器启动在 http://localhost:8080")
	http.ListenAndServe(":8080", nil)
}
