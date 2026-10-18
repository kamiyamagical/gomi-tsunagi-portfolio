#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
# launchd calendar intervals follow the Mac system timezone.
if [ "$(date +%z)" != '+0900' ]; then
  echo 'Macの時間帯を日本標準時に設定してからインストールしてください。' >&2
  exit 1
fi
[ -x bin/daily-job ] || { echo '先に make build-jobs を実行してください。' >&2; exit 1; }
python3 - <<'PY'
import os, pathlib, plistlib
root = pathlib.Path.cwd()
target = pathlib.Path.home() / 'Library/LaunchAgents/jp.gomitsunagi.daily.plist'
target.parent.mkdir(parents=True, exist_ok=True)
(root / 'output/jobs').mkdir(parents=True, exist_ok=True)
config = {
 'Label':'jp.gomitsunagi.daily',
 'ProgramArguments':[str(root / 'bin/daily-job'), '-trigger', 'scheduler'],
 'WorkingDirectory':str(root),
 'StartCalendarInterval':{'Hour':3,'Minute':0},
 'EnvironmentVariables':{'TZ':'Asia/Tokyo'},
 'StandardOutPath':str(root / 'output/jobs/daily.log'),
 'StandardErrorPath':str(root / 'output/jobs/daily.log'),
 'ProcessType':'Background',
}
with target.open('wb') as f: plistlib.dump(config,f)
os.chmod(target,0o600)
print(target)
PY
launchctl bootout "gui/$(id -u)/jp.gomitsunagi.daily" 2>/dev/null || true
launchctl bootstrap "gui/$(id -u)" "$HOME/Library/LaunchAgents/jp.gomitsunagi.daily.plist"
launchctl print "gui/$(id -u)/jp.gomitsunagi.daily"
