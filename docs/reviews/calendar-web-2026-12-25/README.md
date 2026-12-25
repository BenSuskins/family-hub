# Web calendar correctness review

Review handoff only, against `41b093136f1fd0b09490e7c4a8be8b567ff5065d`. Three reproducible user-facing defects in the paired household web display; no application changes yet. Use this draft to implement the fixes, then remove this temporary review evidence before merging if desired.

## 1. [P1] Show events outside the fixed daytime grid

[CalendarApp slot configuration](https://github.com/BenSuskins/family-hub/blob/41b093136f1fd0b09490e7c4a8be8b567ff5065d/web/src/features/display/apps/calendar-app.tsx#L17-L19) and [slot predicate](https://github.com/BenSuskins/family-hub/blob/41b093136f1fd0b09490e7c4a8be8b567ff5065d/web/src/features/display/apps/calendar-app.tsx#L164-L174).

**Reproduction:** The API returns a 06:45 train, 12:15 lunch and 20:30 show on Friday 25 December, London time. The dashboard lists all three; the weekly calendar displays only lunch because the available two-hour slots cover 08:00 up to but excluding 20:00.

![Actual web calendar showing only the lunchtime event](week-missing-events.png)

**Suggested fix:** Add compact Early and Late lanes or adapt the displayed hours to the data, preserving actual times and sort order. Do not add six unnecessary overnight rows. Fit all seven days when the viewport permits; the current 740px modal has a 740px minimum grid plus padding, clipping Sunday even at 1280px.

- [ ] Boundary coverage for 00:00, 06:45, 07:59, 08:00, 19:59, 20:00, 20:30 and 23:59.
- [ ] Each start day shows the event exactly once; preserve visible time and chronological order.
- [ ] Test Europe/London and Europe/Paris, including DST, and inspect desktop/phone layout.

## 2. [P1] Show ongoing multiday events across calendar boundaries

[Dashboard date filtering](https://github.com/BenSuskins/family-hub/blob/41b093136f1fd0b09490e7c4a8be8b567ff5065d/web/src/features/display/model/dashboard-view.ts#L136-L161) and [CalendarApp start-day predicate](https://github.com/BenSuskins/family-hub/blob/41b093136f1fd0b09490e7c4a8be8b567ff5065d/web/src/features/display/apps/calendar-app.tsx#L164-L174).

**Reproduction:** An all-day event, “Away for Christmas”, is returned by the API with start 2026-12-20T00:00:00Z and exclusive end 2026-12-27T00:00:00Z. On 25 December it is missing from both Today and the 21–27 December calendar. The dashboard below displays the three timed events but not the ongoing event.

![Actual dashboard omitting an ongoing all-day event](dashboard-missing-multiday.png)

The server [already includes events overlapping the requested interval](https://github.com/BenSuskins/family-hub/blob/41b093136f1fd0b09490e7c4a8be8b567ff5065d/server/internal/application/calendar/calendar.go#L64-L95); the frontend discards events whose start precedes the displayed range. The development mock's start-only date filtering also conceals this case.

**Suggested fix:** Use day/range intersection in the frontend while keeping all-day dates as civil dates with exclusive end and timed dates in the household time zone. Present an all-day row and one ongoing dashboard item rather than duplicate cards; do not change the server overlap contract.

- [ ] January 3–7 all-day event is visible Jan 3–6, not Jan 7.
- [ ] Sunday/Monday spanning events appear in both weekly views; events starting in a prior week appear in current week and Today.
- [ ] Overnight timed events appear on covered local days; verify London/Paris and DST boundaries, exact-midnight end, and missing end fallback.
- [ ] Update synthetic mock coverage so an overlapping event is actually returned.

## 3. [P1] Distinguish loading and failed weeks from empty weeks

[Unkeyed resource state](https://github.com/BenSuskins/family-hub/blob/41b093136f1fd0b09490e7c4a8be8b567ff5065d/web/src/features/display/hooks/use-kiosk-resource.ts#L29-L56) and [CalendarApp status guard](https://github.com/BenSuskins/family-hub/blob/41b093136f1fd0b09490e7c4a8be8b567ff5065d/web/src/features/display/apps/calendar-app.tsx#L39-L44).

**Reproduction:** Load a successful 21–27 December week, then click Next week while its new request is pending. Header changes to 28 December–3 January; previous data remains but is filtered out by the new date range. Return HTTP 503 after a delay. The calendar stays blank, with no loading status, error or empty-state message. Clicking Today recovers the previous week's event; a successful empty response correctly says “No events this week.”

![Actual empty-looking calendar after HTTP 503](week-load-failed.png)

**Suggested fix:** Associate resource data with the selected request key (path and token). Keep previous data for same-key refresh only, show loading for a different week and surface a retryable error if the request fails. Keep week navigation usable and preserve existing late-response protection.

- [ ] Pending new week displays loading; HTTP 503 displays a useful error and Retry.
- [ ] Successful empty response alone displays “No events this week.”
- [ ] Rapid navigation cannot overwrite current data with a stale response; Today and Retry recover.
- [ ] Same-week refresh failure retains last known data with honest status.

## Verification

- Exact main commit above: 23 existing web tests passed with frozen dependencies and Bun 1.4.4.
- Three separate synthetic React component reproduction tests confirmed the incorrect behaviour; they are not tests of a fix.
- Unmodified Next.js local paired display via Playwright/Chromium, 1280×800 and 390×844, with synthetic calendar responses. All three observed defects matched the component tests. Today recovery and true empty-week control passed.
- Screenshots are from the actual app with synthetic data only. No live household data accessed. No native iOS or Go runtime test; no application implementation or deployment.
