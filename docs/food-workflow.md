# From meal plan to shopping list

Future proposal. No food workflow changes ship with the Today update.

## First useful version

A family member opens Food, selects meals for the week and taps **Review shopping**. They see each ingredient, its source recipe and any matching shopping entry. They can edit quantities, untick what they have and confirm the additions in one step. Closing the review leaves shopping and inventory untouched.

Keep meal planning, shopping and inventory usable independently. A meal entered as free text, such as “Pizza takeaway”, stays on the plan and contributes no guessed ingredients. Explain which meals had no ingredients to review.

## Build in stages

1. Start with one recipe. Preserve ingredient text, quantities and units. Reuse the shared shopping list and its existing permissions. Support editing before submission.
2. Expand to selected dates. Combine only compatible quantities for the same ingredient. Keep “2 onions” and “200 g onion” separate. Show which meals contributed to each total. On retry or concurrent changes, check the current list and prevent duplicate additions.
3. Offer stock hints. Counted inventory with a matching unit can suggest a shortfall. A percentage level or uncertain name match means “Check quantity”. Never silently remove an ingredient from the review.
4. Reuse the existing shopping restock transaction for linked purchases. Only consider suggesting deductions after cooking if the household finds the stock hints reliable. Require confirmation and allow corrections for substitutions and leftovers.

## Example to verify

Two dinners each need 500 g of mince. The pantry has 250 g and the shared list already includes 300 g. With confirmed matches the review offers 450 g more. A second family member buying the mince during review should trigger a revised suggestion before saving. Reopening the same plan after confirmation should offer no further mince.

## Decisions before implementation

- Should the initial review default to selected meals or the whole visible week?
- Should a confirmed addition increase an existing shopping quantity or create a separate line when two people request the same ingredient?
- Which inventory units are reliable enough for automatic arithmetic?

Start with selected meals and explicit confirmation. Test with real household recipes before expanding matching rules. Keep the first release independent of new services, background jobs and automatic stock changes.
