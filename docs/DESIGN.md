# Family Hub design

This guide covers the iOS app and paired wall display. The web client serves
only the QR-paired wall display. The source
tokens live in [`AppTheme.swift`](../ios/FamilyHub/FamilyHub/Components/AppTheme.swift),
[`AppMetrics.swift`](../ios/FamilyHub/Shared/AppMetrics.swift) and
[`globals.css`](../web/src/app/globals.css). Update those files and this
guide together when the visual system changes.

## Product structure

- Keep the iOS app's five top-level areas, in this order: Home, Calendar, Food,
  Goals, and More. Five is the most an iPhone tab bar shows, so add a new feature
  as a row in More unless it belongs in another tab. Keep a separate navigation
  stack for each tab.
- Keep Food and More as overviews with direct links to their features.
- Keep Settings behind the profile photo on Home, not in More. Put things people
  use in More and things people configure in Settings.
- Let admins pair, configure, and disconnect wall displays from the iOS app.
- Keep the web client to two states: pairing before approval and the shared
  household display after approval. Do not add member web navigation or kiosk
  settings.
- Use the wall display layout from the [interactive handoff](prototypes/wall-display.html).

## Today

Use the household clock and one shared Today view. Keep the date and weather in place throughout the day. Show the signed-in person’s chores first, followed by other household members’ chores and unassigned work. Within each group, show overdue work first. Only the signed-in person’s overdue chores can lead the page.

Use personal train preferences. Combine all household calendars in the agenda and tomorrow preview, using each subscription’s configured colour. Give each person’s feeds a distinct colour to distinguish schedules. Meals, shopping, bins and weather stay shared.

Show one prominent action. Give a departure in the next hour priority when it precedes the next event. Otherwise surface an imminent event, dinner from 16:00 until 20:00, overdue work, or the next available appointment. Morning starts at 05:00 with commute and agenda, afternoon at noon with agenda and food, and evening at 17:00 with food and preparation for tomorrow. The evening layout continues until morning.

Unavailable sections appear in the refresh notice. Only show empty states for successful reads.

## Color palette

The iOS app and the wall display use the same Warm Sage values in light and
dark appearance.

| Role | Light | Dark | Use |
|------|-------|------|-----|
| Paper | `#f7f1e7` | `#201f1a` | Main page background |
| Surface | `#fffcf6` | `#2d3028` | Cards and grouped content |
| Ink | `#343c31` | `#f7f0e2` | Primary text |
| Secondary | `#646357` | `#c3beaf` | Supporting text |
| Accent | `#3c654c` | `#bad0ab` | Primary actions, links and keyboard focus |
| On accent | `#ffffff` | `#201f1a` | Text and symbols on accent |
| Border | `#e6dfd2` | `#494a3e` | Dividers |
| Control border | `#8f8a78` web | `#8a8a78` web | Edges of inputs and outlined buttons |
| Sage | `#e6eddd` | `#3e4a37` | Secondary emphasis and meal planning |
| Departure | `#f0e4d2` | `#3c3428` | Travel and leave times |
| Clay | `#8b503c` | `#e0baa0` | Chores, warnings and warm emphasis |
| Destructive | `#9d3c34` | `#f0b6a5` | Destructive actions |

Keep user calendar colors intact. Use a label, icon, or shape with color so
color is never the only status cue. Keep text contrast at WCAG AA levels.

## Spacing, edges and controls

People should not have to work out what lines up, what belongs together or what
they can press. Use the same answer every time, so nobody has to think about it.

### Spacing

- Use 2, 4, 8, 12, 16, 20, 24, 32 or 40. The wall display also has 48 and 56.
  Use smaller steps inside a group than between groups.
- Line page content up with the page title. On iOS, use `pageMargin()`, which
  also matches grouped lists. Use `introRow()` for text that introduces a list.
- Give cards 16 of padding on iOS. Leave 12 between a leading icon and its text.
- Make leading icons, recipe pictures and goal flowers 40, and avatars in rows 32.
- Keep one row height within a surface, and line up its columns.

### Corners

| Size | iOS | Web | Use |
|------|-----|-----|-----|
| Small | 4 | 4 | Event marks in a calendar |
| Control | 12 | 12 | Buttons, fields, tiles, thumbnails and panels inside a card |
| Card | 28 | 24 | Cards on the page |
| Sheet | System | 28 | Dialogs |
| Full | Capsule | 999 | Chips, avatars and round buttons |

### Borders

- Use a divider only between rows, never after the last one. Start it where the
  text starts, using `AppMetrics.dividerInset(after:)` on iOS.
- Give inputs and outlined buttons an edge with at least 3:1 contrast, so people
  can see where to type and press. On the web, use `--outline`.
- Use a thick ring only for the current or selected item.
- Do not outline cards. Their colour separates them from the page. On iOS,
  `groupedCard()` adds an outline when Increase Contrast is on.

### Controls

- Rank actions by weight: filled for the main action, tinted or outlined for the
  next, and text alone for the rest. Use one filled action in a group.
- On a tinted card, put buttons on plain surface so they still look like buttons.
- Show that a press registered. Keep dimmed controls for actions that cannot run.
- Use `statusChip(fill:)` for a status. It is smaller than a button because it is
  not one.

### Checks

`ios/check-design.sh` and `web/src/app/design-system.test.ts` fail when a size,
corner or colour bypasses these rules. The web test also checks text sizes. Dense calendar timelines and drawings are
exempt. Change the rule here before adding a step to either check.

## Typography

- Use the iOS system font and SF Symbols. The large navigation title uses the
  rounded system design and scales with Dynamic Type.
- Use the system rounded sans-serif stack for web text and controls, matching
  the wall-display handoff.
- On iOS, use `sectionTitle()` for a section title that sits on the page, and
  `introRow()` for text that introduces a list. Leave headers in system lists to
  the system.
- On the wall display, use one of these text tokens. They grow with the screen,
  so a larger display can be read from further away.

| Token | 1280 wide | 1920 wide | Use |
|-------|-----------|-----------|-----|
| `--text-number` | 51 | 76 | The time to leave |
| `--text-title` | 35 | 52 | Page title, clock, and the name of an open recipe or event |
| `--text-heading` | 22 | 30 | Card and dialog titles, and event names |
| `--text-body` | 16 | 24 | Items, meals, fields and buttons |
| `--text-small` | 14 | 20 | Details, labels and the app launcher |
| `--text-dense` | 11 | 14 | Inside the week and year grids only |

- Keep labels short and readable. Let user-facing text scale or reflow where
  the platform supports it.

## Icons

Give each feature one icon, and use it everywhere in both apps. Do not reuse a
feature's icon for something else, except that Food shares its cutlery with the
meal plan it opens.

| Feature | iOS (SF Symbols) | Web (Lucide) |
|---------|------------------|--------------|
| Calendar | `calendar` | `CalendarDays` |
| Meals and meal plan | `fork.knife` | `Utensils` |
| Recipes | `book` | `BookOpen` |
| Shopping | `cart` | `ShoppingCart` |
| Inventory | `shippingbox` | `Package` |
| Chores | `checklist` | `ListChecks` |
| Notes | Not in the app | `NotebookPen` |
| Bins | `trash` | `Trash2` |
| Trains | `tram` | `TrainFront` |
| Departures | `car` | `CarFront` |

## Layout and interaction

- Use warm, quiet surfaces and simple rounded cards. Keep information easy to
  scan.
- Give the wall display larger type and generous spacing for across-room
  reading. Keep its app launcher along the bottom edge.
- Make cards fully clickable only when they represent one action. Give each
  control its own target when a card contains multiple actions.
- Keep interactive targets at least 44 points or pixels in their platform's
  touch layouts. Show visible keyboard focus on the web.
- Support Dynamic Type, VoiceOver, increased contrast, reduced transparency,
  and reduced motion on iOS. Respect reduced motion on the web.
- Show loading, empty, unavailable, offline, saving, and failure states where
  the feature needs them. Do not show unknown data as an empty result.

## iOS screen decisions

### Today

- Show meal planning before chores. Keep agenda actions easy to reach.
- Show commute information after the meal plan during the user's selected
  display ranges.
- Label the tab Home and keep Today as the page title.
- Open Settings from the user's profile photo on Home.
- Keep departure cards focused on leave time and travel duration.

### Settings

- Group rows as your account, You, Family and App. Show Family only to admins.
- Keep photo changes and sign-out in Your account, and server address, API tokens
  and backup in Server and data.
- Keep chore categories in Chores, the only feature that uses them.
- Keep the family name, meal week and home location in Family details.
- Keep every notification choice on the Notifications screen, grouped as This iPhone,
  Your goals and Family reminders. Save each change as it is made, and show why
  beside the setting when a save fails.

### Calendar

- Keep Year, Month, Day, and Week views. Year opens Month and Month opens Day with
  the standard slide, back button and back swipe. Do not use the system zoom
  transition: its pinch turns and shrinks the whole screen.
- Pinching only resizes: hours in Day and Week, rows in Month. It never leaves the
  screen, and the day or hour under the fingers stays there.
- Tapping the Calendar tab again goes to today and keeps the current view. Do not
  scroll to the top, which is years ago.
- Page days and weeks sideways with system scrolling, so the next page follows the
  finger. Keep the hour axis still.
- In Month, draw multi-day events as one bar and give events filled chips. Show meals
  and chores below them without a fill, with a coloured symbol.
- Fill today in green. Fill any other selected day in ink.
- Refresh from the view menu or by returning to the app. Vertical pulls belong to
  scrolling.
- Keep Week's seven-day timeline. Keep the all-day area for all-day events: coloured
  bars across the days in Week, and full-width coloured blocks in Day.
- Show meals and chores in a slim area under the all-day events, never at an hour. Use
  names where they fit, and an icon with a number in Week on iPhone. Open the full
  list in a sheet.
- Preserve user calendar colors. Use sage for meals and clay for chores.

### Food and More

- Open Food to Meal Plan and Recipes. Keep the meal week Friday through
  Thursday, and show a recipe symbol when a meal links to a recipe.
- Use one meal-name field for text and recipe search. Preserve the recipe link
  when a user selects a recipe.
- Let people sort the recipe picker by name or by most planned, and remember the
  choice on that iPhone. Show how often each recipe was planned only in that sort.
- Fill my week suggests recipes for a week's empty meals from today onwards. Show the
  suggestions for review, and plan nothing until the user saves. Start with the most
  planned recipes, never repeat one in a week, and say so when nothing fits. Offer Undo
  after saving, and never replace a meal that someone has already planned.
- Open More to Shopping List, Inventory, Chores, Home upkeep and Bills, and show
  admins Send family message. Show what needs buying or restocking in the row, not a second list.
- Bills are direct debits. Show what is left after them and where the money goes,
  monthly or yearly. Do not show paid states, reminders or who owes whom.
- Home upkeep covers services, checks and renewals. Count the next date from the day
  something was done, and offer Undo. Show it on Home only when something is overdue or
  due soon. Do not add paperwork or link it to Bills.
- Hide purchased items after five seconds and offer Undo during that period.
- Keep inventory restock actions linked to their source shopping item.

### Goals

- Log the next step in one tap from the list or Today, and offer Undo.
- Say what to do next. Do not use guilt or list missed periods as failures.
- Show every goal in the Goals tab as a small card, whatever its period. The card
  is a plain surface that fills with sage as progress is logged. Only the flower brings
  its own colour, so Goals sits comfortably beside the other tabs.
- Add goals from the plus button at the top. Do not repeat it among the cards.
- Grow a flower for each goal: seed, sprout, leaves, bud, then a bloom when the
  goal is hit. People choose the flower, and the form previews the card. A goal keeps
  the same variety everywhere in the app. Plants
  never wilt, and a completed one also shows a tick.
- Keep petals and the banner for hitting a goal. Every other log gets a light
  haptic, a small bounce and, for one-tap logs, a “+1” that floats away.
- Let only the empty state move without stopping. With Reduce Motion on, plants
  change stage with no bounce, sway or petals.
- Keep goal notification settings under Settings > Notifications.
- Show recent results beside the current run, so one miss does not hide steady
  effort. Give each result its own shape as well as a color.
- On Today, show each goal as an icon row: its flower on a warm tile, what is next, and
  a progress bar, so the flower is never the only sign of progress.
- Keep one flower in Wins for each goal hit, then list the goals that grew them.
- Do not rank family members against each other.

### Widgets

- Give each widget one subject and one large fact: a time, a date, an amount or a
  count. Everything else supports it. Lists show a count above up to three rows.
- Set the fact in the rounded system font. Use it nowhere else.
- Do not put panels inside a widget. The widget is already a card. The background
  carries the mood instead: the event’s calendar color, sage for bins and goals,
  the departure color for travel, and clay when it is time to leave.
- Show real things: the recipe photo, the household’s bins, the goal’s flower.
- Never let content overflow. When room is short, drop details first, then rows,
  and keep the fact whole. `FamilyHubWidgetsTests` draws every widget at the
  smallest, middle and largest iPhone sizes and fails when anything spills out.
- Design the empty state as carefully as the full one, since many widgets are empty
  most of the day: a short heading on top and one large picture in the corner. Use
  sage when empty is good news, and the plain surface when something needs setting up.
- Tinted and clear Home Screens flatten color, so shape, words and opacity must
  carry the meaning. Hide photos there.
- Ask to come forward in a Smart Stack only when it matters, with the shared scores
  in `WidgetWindow`. Lists such as Shopping never ask.
- “Right now” is the one widget that changes subject. Add a subject only when it
  needs someone at that moment. Bins show on bin night and on no other day.
- Offer a setting only where households differ: whose chores, which goal comes
  first, and which way the trains go. The default must work untouched.
- Do not show yesterday’s plan. A snapshot ends at the household’s midnight.
- Say when a saved snapshot was taken if the server is out of reach. An unknown day
  must not look like a clear one.
- Put the tick at the start of a chore or shopping row. Keep actions direct, and
  report pending and failed saves.
- Show unfinished goals and log one step per tap. Hide the button when a goal needs
  a choice, and when the week, month or year ends, so progress cannot count late.
- Small widgets also appear on Apple HomeView, which a whole room can see. Apply
  WidgetKit privacy redaction to event and trip names, goals, and all money. Leave
  meals, chores, bins, shopping, stock and upkeep visible.
- Never put pay in a widget or its saved snapshot.
- Let low stock go on the shopping list with one tap, and show when it is there.
- Offer a tick only for chores and shopping. An accidental tap on an upkeep job
  would move it on by months, so complete those in the app or with Siri.
- Use absolute event dates for ordering, and skip all-day events in “Up next.”
- Siri answers can be overheard. Say event times, not names.

## Wall display calendar

- Open the calendar on Week. Year is a planner grid that fits the screen: months
  down the left, days 1 to 31 across, weekends shaded and today in green.
- Draw events in Year as bars in their calendar color, across the days they
  cover. Show two bars on a day, longest events first, and count the rest.
- Tap a day in Year to open its week. Each week of a month is one target, because
  a single day is too narrow.

## Wall display meal timing

- Show breakfast as the next meal before 11:00, lunch from 11:00, and dinner
  from 16:00 to 18:00 in the household's local time.
- From 20:30, preview tomorrow's plan and mark breakfast as next.
- Label the next slot in text, even when it has no planned meal. Open the meal
  editor at the selected date and meal type when a slot is tapped.

## Wall display low-stock review

- Open Getting low to the low-stock shortlist. The Inventory launcher still
  opens All items. Use the configured stock threshold, including equality.
- In the shortlist, offer an explicit Add to shopping list action linked to
  the inventory item. Show when the item is already on the active shopping
  list. Adding a grocery must not change its stock.

## References

- [Apple Human Interface Guidelines: Tab bars](https://developer.apple.com/design/human-interface-guidelines/tab-bars)
- [Apple Human Interface Guidelines: Materials](https://developer.apple.com/design/human-interface-guidelines/materials)
- [Apple Human Interface Guidelines: Color](https://developer.apple.com/design/human-interface-guidelines/color)
- [Apple Human Interface Guidelines: Buttons](https://developer.apple.com/design/human-interface-guidelines/buttons)
- [Apple Human Interface Guidelines: Accessibility](https://developer.apple.com/design/human-interface-guidelines/accessibility)
