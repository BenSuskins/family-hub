#!/usr/bin/env bash
# Finds sizes and colours that bypass the design system in docs/DESIGN.md.
# CI runs this beside SwiftLint, whose static Linux build cannot run custom rules.
set -euo pipefail
cd "$(dirname "$0")/FamilyHub"

# Dense calendars and drawings set their own sizes. The share extension does not compile Shared.
drawings='Calendar(Timeline|AllDay|Months)View|GoalPlant|AvatarCrop'
failed=0

check() {
  local message=$1 pattern=$2 exempt=$3 matches
  matches=$(find FamilyHub FamilyHubWidgets ShareExtension Shared -name '*.swift' -print0 \
    | xargs -0 grep -HnE "$pattern" | grep -vE "^[^:]*($exempt)" || true)
  if [ -n "$matches" ]; then
    printf '%s\n%s\n\n' "$message" "$matches"
    failed=1
  fi
}

step='(3|5|6|7|9|1[013-5789]|2[1235-9]|3[013-9]|4[1-9]|[5-9][0-9]|[0-9]{3,})'
check 'Use a step on the spacing scale: 2, 4, 8, 12, 16, 20, 24, 32 or 40.' \
  "(spacing: |\.padding\((\.[a-z]+, )?)$step([^0-9]|$)" "$drawings"
check 'Use AppRadius, or groupedCard() for a card.' \
  'cornerRadius: [0-9]' 'ShareExtension|CalendarAgendaView'
check 'Use an AppTheme colour, so light, dark and increased contrast stay in step.' \
  'Color\.accentColor|foregroundStyle\(\.(secondary|white)\)|SystemFill' 'ShareExtension|CalendarTimelineView'

exit "$failed"
