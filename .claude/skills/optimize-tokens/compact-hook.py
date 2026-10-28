#!/usr/bin/env python3
# PreToolUse-хук для Bash: шумные команды с полным выводом (go test без -run, wails build, сборка фронтенда)
# отклоняются с подсказкой краткого варианта task *:q. Обход — комментарий «# full-output» в команде.
import json
import re
import sys

cmd = json.load(sys.stdin).get("tool_input", {}).get("command", "")
if "# full-output" in cmd or re.search(r"\btask\b", cmd):
    sys.exit(0)

S = r"(?:^|[;&|(]\s*)"  # команда в начале или после ; && || | (
rules = [
    (S + r"go test\b(?!.*\s-run\b)", "task test:q (или task test:q -- ./pkg/... -run '^TestX$'); go test -run '^TestX$' -v — только для одного теста"),
    (S + r"wails build\b", "task build:q"),
    (S + r"(?:npm run build|npx vue-tsc|vue-tsc|npx vite build|vite build)\b", "task fe:check:q"),
    (S + r"golangci-lint run\b", "task lint:q"),
]
for pat, hint in rules:
    if re.search(pat, cmd, re.M):
        print(f"Полный вывод расходует контекст: используйте {hint}. "
              f"Если полный вывод действительно нужен, добавьте в команду «# full-output».", file=sys.stderr)
        sys.exit(2)
