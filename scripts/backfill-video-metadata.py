#!/usr/bin/env python3
"""Dry-run by default; repair only missing metadata on ready local video resources.

Run while workers are idle. --apply requires a new backup filename. No media is
rewritten, no upstream API is called, and existing nonzero metadata is preserved.
"""
import argparse
import json
import math
import os
from pathlib import Path
import sqlite3
import subprocess


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--data-dir', required=True, type=Path)
    parser.add_argument('--ffprobe', default='ffprobe')
    parser.add_argument('--apply', action='store_true')
    parser.add_argument('--backup', type=Path)
    args = parser.parse_args()
    db = sqlite3.connect(f'file:{args.data_dir / "open_ai_canvas.db"}?mode={"rw" if args.apply else "ro"}', uri=True)
    db.row_factory = sqlite3.Row
    if args.apply:
        if not args.backup or args.backup.exists():
            parser.error('--apply requires a new --backup path')
        fd = os.open(args.backup, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
        os.close(fd)
        with sqlite3.connect(args.backup) as backup:
            db.backup(backup)
    root = (args.data_dir / 'resources').resolve()
    updates = {}
    for row in db.execute("SELECT id,object_key,width,height,duration_ms FROM resources WHERE kind='video' AND status='ready' AND provider='local' AND (width=0 OR height=0 OR duration_ms=0)"):
        path = (root / row['object_key']).resolve()
        if not path.is_relative_to(root) or not path.is_file():
            continue
        try:
            meta = json.loads(subprocess.check_output([args.ffprobe, '-v', 'error', '-select_streams', 'v:0', '-show_streams', '-show_format', '-of', 'json', str(path)], timeout=15))
            stream = meta['streams'][0]
            w, h = stream['width'], stream['height']
            rotation = float(stream.get('tags', {}).get('rotate', 0))
            for side in stream.get('side_data_list', []):
                rotation = float(side.get('rotation', rotation))
            if abs(rotation % 180) == 90:
                w, h = h, w
            seconds = float(meta.get('format', {}).get('duration') or stream.get('duration', 0))
            if not math.isfinite(seconds) or seconds <= 0 or w <= 0 or h <= 0:
                continue
            updates[row['id']] = (row['width'] or w, row['height'] or h, row['duration_ms'] or math.ceil(seconds * 1000))
        except (ValueError, KeyError, IndexError, subprocess.SubprocessError):
            print('Probe failed:', row['id'])
    def patch(value):
        changed = False
        if isinstance(value, dict):
            identifier = value.get('resourceId') or str(value.get('storageKey', '')).removeprefix('resource:')
            if identifier in updates:
                for key, number in zip(('width', 'height', 'durationMs'), updates[identifier]):
                    if not value.get(key):
                        value[key] = number
                        changed = True
            for child in value.values():
                changed = patch(child) or changed
        elif isinstance(value, list):
            for child in value:
                changed = patch(child) or changed
        return changed
    tasks = []
    for row in db.execute("SELECT id,result_json FROM tasks WHERE status='succeeded' AND type='canvas_video'"):
        try:
            result = json.loads(row['result_json'])
        except (TypeError, ValueError):
            continue
        if patch(result):
            tasks.append((json.dumps(result, ensure_ascii=False), row['id'], row['result_json']))
    if args.apply:
        with db:
            for identifier, (w, h, d) in updates.items():
                db.execute('UPDATE resources SET width=CASE WHEN width=0 THEN ? ELSE width END,height=CASE WHEN height=0 THEN ? ELSE height END,duration_ms=CASE WHEN duration_ms=0 THEN ? ELSE duration_ms END WHERE id=?', (w,h,d,identifier))
            for updated, identifier, previous in tasks:
                db.execute('UPDATE tasks SET result_json=? WHERE id=? AND result_json=?', (updated,identifier,previous))
    print(json.dumps({'applied':args.apply,'resources':len(updates),'taskResults':len(tasks)}))


if __name__ == '__main__':
    main()
