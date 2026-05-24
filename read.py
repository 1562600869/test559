#!/usr/bin/env python3
import argparse
import json
import os
import sys
from datetime import datetime

DATA_FILE = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'reading.json')


def load_data():
    if not os.path.exists(DATA_FILE):
        return {'books': []}
    with open(DATA_FILE, 'r', encoding='utf-8') as f:
        return json.load(f)


def save_data(data):
    with open(DATA_FILE, 'w', encoding='utf-8') as f:
        json.dump(data, f, ensure_ascii=False, indent=2)


def add_book(title, pages):
    data = load_data()
    for book in data['books']:
        if book['title'] == title:
            print(f'错误：书籍 "{title}" 已存在')
            sys.exit(1)
    now = datetime.now().isoformat(timespec='minutes')
    data['books'].append({
        'title': title,
        'total_pages': pages,
        'current_page': 0,
        'status': 'reading',
        'created_at': now,
        'updated_at': now,
        'finished_at': None
    })
    save_data(data)
    print(f'已添加：{title}（共 {pages} 页）')


def update_progress(title, page):
    data = load_data()
    for book in data['books']:
        if book['title'] == title:
            if page < 0:
                print(f'错误：页数不能为负数')
                sys.exit(1)
            if page > book['total_pages']:
                confirm = input(f'输入页数（{page}）超过总页数（{book["total_pages"]}），请输入y确认标记为已读完，或重新输入正确页数: ').strip().lower()
                if confirm == 'y':
                    book['current_page'] = book['total_pages']
                    book['status'] = 'finished'
                    book['updated_at'] = datetime.now().isoformat(timespec='minutes')
                    book['finished_at'] = datetime.now().isoformat(timespec='minutes')
                    print(f'已标记完成：{title}')
                    save_data(data)
                else:
                    print('已取消操作')
                return
            book['current_page'] = page
            book['updated_at'] = datetime.now().isoformat(timespec='minutes')
            if page == book['total_pages']:
                book['status'] = 'finished'
                book['finished_at'] = datetime.now().isoformat(timespec='minutes')
                print(f'恭喜！已读完 {title}')
            else:
                percent = (page / book['total_pages']) * 100
                print(f'已更新：{title} - 第 {page} / {book["total_pages"]} 页 ({percent:.1f}%)')
            save_data(data)
            return
    print(f'错误：未找到书籍 "{title}"')
    sys.exit(1)


def mark_done(title):
    data = load_data()
    for book in data['books']:
        if book['title'] == title:
            book['current_page'] = book['total_pages']
            book['status'] = 'finished'
            book['updated_at'] = datetime.now().isoformat(timespec='minutes')
            book['finished_at'] = datetime.now().isoformat(timespec='minutes')
            print(f'已标记完成：{title}')
            save_data(data)
            return
    print(f'错误：未找到书籍 "{title}"')
    sys.exit(1)


def list_books():
    data = load_data()
    if not data['books']:
        print('暂无书籍记录')
        return

    current_year = datetime.now().year
    finished_this_year = sum(
        1 for b in data['books']
        if b['status'] == 'finished'
        and b['finished_at']
        and datetime.fromisoformat(b['finished_at']).year == current_year
    )

    print(f'今年已读完：{finished_this_year} 本\n')

    for book in data['books']:
        percent = (book['current_page'] / book['total_pages']) * 100
        updated = datetime.fromisoformat(book['updated_at']).strftime('%Y-%m-%d %H:%M')
        status_icon = '✅' if book['status'] == 'finished' else '📖'
        print(f'{status_icon} {book["title"]}')
        print(f'   进度：{book["current_page"]} / {book["total_pages"]} 页 ({percent:.1f}%)')
        print(f'   更新：{updated}')
        if book['status'] == 'finished' and book['finished_at']:
            finished = datetime.fromisoformat(book['finished_at']).strftime('%Y-%m-%d')
            print(f'   完成：{finished}')
        print()


def main():
    parser = argparse.ArgumentParser(description='阅读进度追踪器')
    subparsers = parser.add_subparsers(dest='command', required=True)

    add_parser = subparsers.add_parser('add', help='添加一本书')
    add_parser.add_argument('title', help='书名')
    add_parser.add_argument('--pages', type=int, required=True, help='总页数')

    progress_parser = subparsers.add_parser('progress', help='更新阅读进度')
    progress_parser.add_argument('title', help='书名')
    progress_parser.add_argument('page', type=int, help='当前读到的页数')

    subparsers.add_parser('list', help='列出所有书籍')

    done_parser = subparsers.add_parser('done', help='标记读完')
    done_parser.add_argument('title', help='书名')

    args = parser.parse_args()

    if args.command == 'add':
        add_book(args.title, args.pages)
    elif args.command == 'progress':
        update_progress(args.title, args.page)
    elif args.command == 'list':
        list_books()
    elif args.command == 'done':
        mark_done(args.title)


if __name__ == '__main__':
    main()
