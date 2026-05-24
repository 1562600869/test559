let currentRoomCode = '';
let currentPlayerId = '';
let isHost = false;
let currentQuestionIdx = 0;
let totalQuestions = 0;
let timeLeft = 0;
let timerInterval = null;
let answered = false;
let myScore = 0;
let myStreak = 0;
let selectedOption = '';
let eventSource = null;

const API_BASE = '';

document.addEventListener('DOMContentLoaded', () => {
    initNavigation();
    initQuestionForm();
    loadQuestions();
    loadRecords();
    initButtons();
});

function initNavigation() {
    document.querySelectorAll('.nav-btn').forEach(btn => {
        btn.addEventListener('click', () => {
            const page = btn.dataset.page;
            if (['home', 'questions', 'records'].includes(page)) {
                showPage(page);
                document.querySelectorAll('.nav-btn').forEach(b => b.classList.remove('active'));
                btn.classList.add('active');
            }
        });
    });
}

function showPage(pageName) {
    document.querySelectorAll('.page').forEach(p => p.classList.add('hidden'));
    document.getElementById(`page-${pageName}`).classList.remove('hidden');
}

function initButtons() {
    document.getElementById('create-room').addEventListener('click', createRoom);
    document.getElementById('join-room').addEventListener('click', joinRoom);
    document.getElementById('add-question-btn').addEventListener('click', () => {
        document.getElementById('question-modal').classList.remove('hidden');
    });
    document.getElementById('cancel-question').addEventListener('click', () => {
        document.getElementById('question-modal').classList.add('hidden');
    });
    document.getElementById('start-quiz').addEventListener('click', startQuiz);
    document.getElementById('back-home').addEventListener('click', goHome);
}

function initQuestionForm() {
    document.getElementById('question-form').addEventListener('submit', async (e) => {
        e.preventDefault();
        
        const type = document.getElementById('q-type').value;
        const content = document.getElementById('q-content').value;
        const image = document.getElementById('q-image').value;
        const optionsText = document.getElementById('q-options').value;
        const answer = document.getElementById('q-answer').value;
        const category = document.getElementById('q-category').value;
        const difficulty = document.getElementById('q-difficulty').value;
        const timeLimit = parseInt(document.getElementById('q-timelimit').value);

        const options = optionsText.split('\n').filter(o => o.trim());

        try {
            const res = await fetch(`${API_BASE}/api/questions`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    type, content, image_url: image, options, answer, category, difficulty, time_limit: timeLimit
                })
            });
            
            if (res.ok) {
                document.getElementById('question-modal').classList.add('hidden');
                document.getElementById('question-form').reset();
                loadQuestions();
            }
        } catch (err) {
            console.error('添加题目失败:', err);
        }
    });
}

async function loadQuestions() {
    try {
        const res = await fetch(`${API_BASE}/api/questions`);
        const questions = await res.json();
        const container = document.getElementById('questions-list');
        
        const typeLabels = { single: '单选', multi: '多选', judge: '判断', fill: '填空' };
        const difficultyLabels = { easy: '简单', medium: '中等', hard: '困难' };

        container.innerHTML = questions.map(q => `
            <div class="question-item">
                <button class="delete-btn" onclick="deleteQuestion(${q.id})">删除</button>
                <span class="question-type type-${q.type}">${typeLabels[q.type] || q.type}</span>
                <div class="question-content">${q.content}</div>
                <div class="question-meta">
                    <span>分类: ${q.category || '未分类'}</span>
                    <span>难度: ${difficultyLabels[q.difficulty] || q.difficulty}</span>
                    <span>限时: ${q.time_limit}秒</span>
                </div>
            </div>
        `).join('');
    } catch (err) {
        console.error('加载题目失败:', err);
    }
}

async function deleteQuestion(id) {
    if (!confirm('确定删除此题？')) return;
    try {
        await fetch(`${API_BASE}/api/questions/${id}`, { method: 'DELETE' });
        loadQuestions();
    } catch (err) {
        console.error('删除失败:', err);
    }
}

async function loadRecords() {
    try {
        const res = await fetch(`${API_BASE}/api/records`);
        const records = await res.json();
        const container = document.getElementById('records-list');
        
        container.innerHTML = records.map(r => `
            <div class="record-item">
                <div class="record-header">
                    <span class="record-room">房间: ${r.room_code}</span>
                    <span class="record-date">${r.created_at}</span>
                </div>
                <div>${r.player_name}: <span class="record-score">${r.score}</span> 分</div>
            </div>
        `).join('');
    } catch (err) {
        console.error('加载记录失败:', err);
    }
}

async function createRoom() {
    const name = document.getElementById('host-name').value.trim();
    if (!name) {
        alert('请输入昵称');
        return;
    }

    try {
        const res = await fetch(`${API_BASE}/api/rooms`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ host_name: name, question_ids: [] })
        });
        
        const data = await res.json();
        currentRoomCode = data.room_code;
        currentPlayerId = data.host_id;
        isHost = true;

        document.getElementById('display-room-code').textContent = currentRoomCode;
        showPage('host');
        
        updatePlayersList([{ id: currentPlayerId, name, score: 0, streak: 0 }]);
        
        connectSSE();
        
        alert(`房间创建成功！房间号: ${currentRoomCode}`);
    } catch (err) {
        console.error('创建房间失败:', err);
        alert('创建房间失败');
    }
}

async function joinRoom() {
    const name = document.getElementById('join-name').value.trim();
    const code = document.getElementById('room-code').value.trim().toUpperCase();
    
    if (!name || !code) {
        alert('请输入昵称和房间号');
        return;
    }

    try {
        const res = await fetch(`${API_BASE}/api/join`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ name, room_code: code })
        });
        
        if (!res.ok) {
            const err = await res.text();
            alert(err);
            return;
        }
        
        const data = await res.json();
        currentRoomCode = data.room_code;
        currentPlayerId = data.player_id;
        isHost = false;

        showPage('player');
        connectSSE();
    } catch (err) {
        console.error('加入房间失败:', err);
        alert('加入房间失败');
    }
}

function connectSSE() {
    if (eventSource) {
        eventSource.close();
    }

    eventSource = new EventSource(`${API_BASE}/api/sse?room=${currentRoomCode}&player=${currentPlayerId}`);

    eventSource.onmessage = (event) => {
        try {
            const data = JSON.parse(event.data);
            handleSSEMessage(data);
        } catch (e) {
            console.error('SSE消息解析失败:', e);
        }
    };

    eventSource.onerror = (err) => {
        console.error('SSE连接错误:', err);
    };
}

function handleSSEMessage(data) {
    switch (data.type) {
        case 'player_joined':
            if (isHost) {
                updatePlayersList(data.players);
                updateLeaderboard(data.players);
            }
            break;
            
        case 'quiz_started':
            currentQuestionIdx = 0;
            totalQuestions = data.total;
            renderQuestion(data.question);
            break;
            
        case 'new_question':
            currentQuestionIdx = data.question_idx;
            renderQuestion(data.question);
            break;
            
        case 'time_up':
            if (isHost) {
                updateLeaderboard(data.leaderboard);
            }
            break;
            
        case 'quiz_finished':
            showFinishedScreen(data.leaderboard);
            break;
    }
}

function updatePlayersList(players) {
    const container = document.getElementById('players-list');
    container.innerHTML = players.map(p => `
        <div class="player-item">
            <span>${p.name}</span>
            <span>${p.score}分</span>
        </div>
    `).join('');
}

function updateLeaderboard(players) {
    const sorted = [...players].sort((a, b) => b.score - a.score);
    const container = document.getElementById('leaderboard');
    
    container.innerHTML = sorted.map((p, idx) => {
        let rankClass = 'other';
        if (idx === 0) rankClass = 'rank-1';
        else if (idx === 1) rankClass = 'rank-2';
        else if (idx === 2) rankClass = 'rank-3';
        
        return `
            <div class="leaderboard-item ${rankClass}">
                <span>${idx + 1}. ${p.name}</span>
                <span>${p.score}分</span>
            </div>
        `;
    }).join('');
}

function renderQuestion(question) {
    answered = false;
    selectedOption = '';
    clearInterval(timerInterval);
    timeLeft = question.time_limit;

    const typeLabels = { single: '单选题', multi: '多选题', judge: '判断题', fill: '填空题' };
    const typeLabel = typeLabels[question.type] || question.type;

    let optionsHtml = '';
    if (question.type === 'fill') {
        optionsHtml = `
            <input type="text" class="fill-input" id="fill-answer" placeholder="请输入答案">
            <button class="submit-btn" onclick="submitFillAnswer()">提交答案</button>
        `;
    } else {
        optionsHtml = question.options.map((opt, idx) => {
            const label = String.fromCharCode(65 + idx);
            return `<button class="option-btn" onclick="selectOption('${label}', this)">${label}. ${opt}</button>`;
        }).join('');
        if (question.type !== 'judge') {
            optionsHtml += `<button class="submit-btn" onclick="submitAnswer()" id="submit-answer-btn" disabled>提交答案</button>`;
        }
    }

    const questionHtml = `
        <div class="question-header">
            <div class="progress">${typeLabel} | 第 ${currentQuestionIdx + 1}/${totalQuestions} 题</div>
            <div class="timer" id="timer">${timeLeft}s</div>
        </div>
        ${question.image_url ? `<img src="${question.image_url}" class="question-image" alt="题目图片">` : ''}
        <div class="question-text">${question.content}</div>
        <div class="options-container">
            ${optionsHtml}
        </div>
    `;

    if (isHost) {
        document.getElementById('quiz-content').innerHTML = questionHtml;
        document.getElementById('start-quiz').style.display = 'none';
    } else {
        document.getElementById('player-quiz-content').innerHTML = questionHtml;
    }

    startTimer();
}

function startTimer() {
    const timerEl = document.getElementById('timer');
    
    timerInterval = setInterval(() => {
        timeLeft--;
        if (timerEl) {
            timerEl.textContent = `${timeLeft}s`;
            
            if (timeLeft <= 5) {
                timerEl.classList.add('danger');
                timerEl.classList.remove('warning');
            } else if (timeLeft <= 10) {
                timerEl.classList.add('warning');
            }
        }
    }, 1000);
}

function selectOption(label, btn) {
    if (answered || isHost) return;
    
    if (btn.closest('.options-container').querySelectorAll('.option-btn').forEach(b => {
        b.classList.remove('selected');
    }));
    btn.classList.add('selected');
    selectedOption = label;
    
    const submitBtn = document.getElementById('submit-answer-btn');
    if (submitBtn) submitBtn.disabled = false;
}

async function submitAnswer() {
    if (answered || !selectedOption) return;
    await submitAnswerAuto(selectedOption);
}

async function submitFillAnswer() {
    if (answered) return;
    const answer = document.getElementById('fill-answer').value.trim();
    await submitAnswerAuto(answer);
}

async function submitAnswerAuto(answer) {
    answered = true;
    
    try {
        const res = await fetch(`${API_BASE}/api/answer`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                room_code: currentRoomCode,
                player_id: currentPlayerId,
                answer: answer,
                question_idx: currentQuestionIdx
            })
        });
        
        const data = await res.json();
        
        myScore = data.score;
        myStreak = data.streak;
        
        if (!isHost) {
            document.getElementById('my-score').textContent = myScore;
            document.getElementById('my-streak').textContent = myStreak;
            
            showAnswerResult(data.correct);
        }
    } catch (err) {
        console.error('提交答案失败:', err);
    }
}

function showAnswerResult(correct) {
    const buttons = document.querySelectorAll('.option-btn');
    buttons.forEach(btn => {
        btn.disabled = true;
        if (btn.classList.contains('selected')) {
            btn.classList.add(correct ? 'correct' : 'wrong');
        }
    });
}

async function showQuestionStats() {
    try {
        const res = await fetch(`${API_BASE}/api/stats/${currentRoomCode}/${currentQuestionIdx}`);
        const stats = await res.json();
        
        const statsHtml = `
            <div class="stats-panel">
                <h4>答题统计 (正确率: ${stats.accuracy.toFixed(1)}%)</h4>
                <div class="option-stats">
                    ${Object.entries(stats.option_counts || {}).map(([opt, count]) => `
                        <div class="option-stat">
                            <span>${opt}</span>
                            <div class="stat-bar">
                                <div class="stat-fill ${opt === stats.correct_answer ? 'correct' : ''}" style="width: ${stats.total > 0 ? (count / stats.total * 100) : 0}%"></div>
                            </div>
                            <span>${count}人</span>
                        </div>
                    `).join('')}
                </div>
                <p>正确答案: <strong>${stats.correct_answer}</strong></p>
            </div>
            <div class="next-btn-container">
                <button class="btn primary next-btn" onclick="nextQuestion()">
                    ${currentQuestionIdx < totalQuestions - 1 ? '下一题' : '查看结果'}
                </button>
            </div>
        `;
        
        document.getElementById('quiz-content').innerHTML += statsHtml;
    } catch (err) {
        console.error('获取统计失败:', err);
    }
}

async function nextQuestion() {
    try {
        await fetch(`${API_BASE}/api/next/${currentRoomCode}`, { method: 'POST' });
    } catch (err) {
        console.error('进入下一题失败:', err);
    }
}

async function startQuiz() {
    try {
        await fetch(`${API_BASE}/api/start/${currentRoomCode}`, { method: 'POST' });
    } catch (err) {
        console.error('开始竞赛失败:', err);
    }
}

function showFinishedScreen(leaderboard) {
    clearInterval(timerInterval);
    
    const sorted = [...leaderboard].sort((a, b) => b.score - a.score);
    const winner = sorted[0];
    
    const finishedHtml = `
        <div class="finished-screen">
            <h2>🎉 竞赛结束！</h2>
            <div class="winner">
                冠军: ${winner.name} - ${winner.score} 分
            </div>
            <div class="leaderboard">
                ${sorted.map((p, idx) => {
                    let rankClass = 'other';
                    if (idx === 0) rankClass = 'rank-1';
                    else if (idx === 1) rankClass = 'rank-2';
                    else if (idx === 2) rankClass = 'rank-3';
                    return `
                        <div class="leaderboard-item ${rankClass}">
                            <span>${idx + 1}. ${p.name}</span>
                            <span>${p.score}分</span>
                        </div>
                    `;
                }).join('')}
            </div>
            <br>
            <button class="btn primary" onclick="goHome()" style="width: auto; padding: 15px 40px;">返回首页</button>
        </div>
    `;
    
    if (isHost) {
        document.getElementById('quiz-content').innerHTML = finishedHtml;
    } else {
        document.getElementById('player-quiz-content').innerHTML = finishedHtml;
    }
}

function goHome() {
    clearInterval(timerInterval);
    if (eventSource) {
        eventSource.close();
        eventSource = null;
    }
    
    currentRoomCode = '';
    currentPlayerId = '';
    isHost = false;
    myScore = 0;
    myStreak = 0;
    
    document.getElementById('my-score').textContent = '0';
    document.getElementById('my-streak').textContent = '0';
    document.getElementById('host-name').value = '';
    document.getElementById('join-name').value = '';
    document.getElementById('room-code').value = '';
    
    showPage('home');
    document.querySelectorAll('.nav-btn').forEach(b => b.classList.remove('active'));
    document.querySelector('[data-page="home"]').classList.add('active');
}
