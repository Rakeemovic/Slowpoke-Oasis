# UI guidelines

How the app looks and why, so new screens fit in. The building blocks live in
`frontend/src/components/`; this page says when to use which.

## Principles

These follow established guidance rather than taste alone: Apple's Human
Interface Guidelines, Material Design 3, Nielsen's usability heuristics and
"Refactoring UI" (Wathan, Schoger).

- **One main action per screen.** It is the filled button, or the floating
  button at the bottom right on list screens that set things up, such as
  "New pot" (`FloatingAction`). Everything else is outlined, ghost or a list
  row. Capturing something new (a booking, later a quest or an item) always
  goes through the "+" in the bottom bar, never a button of its own.
- **Hierarchy by size and weight, not by colour.** The display font (Nunito)
  is only for headings and large amounts. Secondary text is
  `text-muted-foreground`, small section titles use `Text variant="overline"`.
- **Colour has meaning.** Turquoise (`primary`) marks what can be pressed or
  is the app's own; green (`positive`) is money coming in; red
  (`destructive`) is a problem (overspent, overdue, a destructive action);
  amber (`warning`) asks for attention. Expenses stay in the text colour,
  because spending is normal, not an error. Nothing relies on colour alone:
  there is always a text or an icon as well.
- **Colour = place.** Each module wears one fixed colour, in both schemes:
  Money teal (`money`), Quests violet (`quests`), Shopping orange
  (`shopping`), Oasis gold (`gold`). **Gold** also marks coins and XP
  everywhere and is never used for euros, so the two never look alike.
  Every colour has a strong tone (text, icons, fills), a `soft` tone
  (surfaces) and a `border` tone; dark mode tones the soft colours down.
  Screens take them from `moduleHue(module)` or `GOLD_HUE`
  (`src/lib/hues.ts`) and never write the classes themselves. Text on a
  strong fill uses `text-primary-foreground`. All pairs reach at least
  4.5:1.
- **Every item has a face.** Categories, pots and members get an icon tile in
  a hue derived from their ID (`src/lib/hues.ts`), so lists can be scanned
  without reading. Icons of the default categories: `src/lib/icons.ts`.
- **Group related things** in a `ListSection` with a title, like iOS settings.
  Lists of bookings are grouped by day ("Today", "Yesterday", …).
- **Touch targets** are at least 44 px high (buttons `h-12`, inputs `h-12`,
  rows `min-h-14`).
- **Amounts** use `Amount`: tabular figures, so columns line up.
- **Nothing is ever blank.** Loading shows `Skeleton` placeholders of the
  final size; empty lists show an `EmptyState` that says what would be here
  and how to add it; errors show `ErrorMessage` with "Try again".
- **Feedback after actions.** Saving, deleting or restoring confirms with a
  short toast (`toast.success` from sonner-native) at the top.
- **Progressive disclosure.** Rarely used inputs appear on request (e.g.
  "New category" in the booking form), rarely used screens sit under the
  "More" pill.
- **Motion explains, never decorates.** Only the large balance counts up
  (`NumberTicker`), lists fade in (`BlurFade`) and rings fill
  (`CircularProgress`: budget spent, days left in the pay period). In a `Segmented` control one indicator slides to the
  chosen option, and content that depends on it (`SegmentContent`) fades in.
  All of it is skipped when the system asks for reduced motion. Note: an
  `Animated.View` ignores NativeWind classes once it has an animated style or
  an entering animation; put the classes on a plain `View` inside it.

## Navigation

The signed-in app has one bottom bar: **Home · Lists · + · Search · Me**
(`src/app/(tabs)/`). "+" is not a tab but a raised button that opens the
capture sheet (`CaptureSheet`), the one place to add something new. Tabs
choose what: Expense or Quest (Item follows with its module). Inside a
module the sheet starts with its type, elsewhere with the type captured last
on this device. A quest needs only a title, with an optional row of sizes
(`QuestSizePicker`, XS to XXL, an "i" explains them); everything else is set
on the quest's edit screen, and the quest lands in the backlog. An expense
or income uses `BookingForm`: inside a ledger it books into that ledger,
elsewhere into the personal ledger, and the line under the amount
(`BookingTarget`, "Personal · Main") unfolds to change ledger and pot.
Categories are a grid of icon tiles (`CategoryGrid`). "Me"
holds the account settings, creating a household and signing out. Home is
a stack (`src/app/(tabs)/(home)/`): the hub and the modules opened from it
(Money with its ledgers, Quests, …) stay inside the tab, so the bar and "+"
stay in view. Forms and details open on top of the bar with a back button.

Home is a hub: a search field that leads to Search, and one `ModuleTile` per
module (Money, Quests, Shopping, Oasis) in the module's colour. A tile may
show one glance value (Money: what is safe to spend today) and never more;
the hub stays short and is not a feed. A module that is not built yet opens a
`ModulePlaceholder` that says what it will hold, so no tile leads nowhere. On the web, tabs that are
not open stay in the page as `inert`; their content hides itself through
`Screen`, and their header is not shown (`showsHeader`).

Search finds bookings in all ledgers (rule X23) and later quests and items.
Its field gets the focus whenever the tab opens empty, so the field on Home
leads straight to typing. It searches once typing pauses and only for
queries the server accepts (2 characters, or an amount); otherwise, and
before typing, an empty state says what can be found. Results are one list,
newest first, each a `TransactionRow` led by its ledger and day
("Flat · Today"), with "Load more" at the end; tapping one opens it like in
its ledger's list.

Quests opens on the pill **Today**, the door choice: always three doors
for the main quests of the day, a free one as a dashed card that opens the
backlog to pick a quest (`PickQuestSheet`; when Today is full, main quests
are greyed out with a hint, quick quests always fit), and the side chambers
(quick quests, XS) below. Done quests stay in view, ticked off. Each open
quest has "Later", which returns it to the backlog without any mark. Open
quests of an earlier day are never overdue: a card at the top offers them
again (`CarryOverCard`, rule Q15). The pill **Backlog** lists every quest:
open ones first, then done ones. Each row (`QuestRow`) has a round check box
to tick the quest off or open it again, and the rest of the row opens the
edit screen (title, size, category, due date, note, "On Today", "Takes
courage", delete). Due dates stay neutral: no "overdue", no red. Brand
terms (doors, side chambers, free door) come from the lexicon.

Inside a module, its parts are **pills** at the top (`ModulePills`, a
`Segmented` in the module's colour), never a second tab bar: the bar at the
bottom belongs to the whole app. A ledger has four: **Overview** (balance,
safe to spend, quick actions, due payments, bookings), **Budget**, **Pots**
and **More** (transfer, move, reconcile, recurring payments, categories,
members, deleted bookings). The pills drive a Tabs navigator, so each part
keeps its place when switching.

The Overview's balance card shows the estimated account balance large in
the text colour; below a divider, safe to spend per day in the Money colour,
the amount until the end of the period, and a ring with the days left.

Money opens straight into a ledger: the one used last on this device, else
the personal ledger. Above the pills, the ledger's name is a button
(`LedgerSwitch`) that opens a sheet with all ledgers and their balances;
picking one opens the same part of that ledger. A `BottomSheet` is the
pattern for such short choices. Forms and details open on top with a back
button.

## Wording

UI texts are written in English directly in the code. The one exception are
the brand terms of the game world (Oasis, Guild, Quest, Coins, …): they live
in `src/lib/lexicon.ts`, each with a game word and a plain neutral word, and
screens read them through `useLexicon()`. Under Me, "Game terms" switches
between the two on this device; game terms are the default. Add a new brand
term to the lexicon before a screen uses it, and never write one out in a
screen.

## Libraries

- Components: shadcn via React Native Reusables (`src/components/ui/`).
- Icons: lucide-react-native.
- Toasts: sonner-native (the React Native port of Sonner).
- Motion: React Native Reanimated. Magic UI components are web-only, so a few
  are ported in `src/components/magic/`.
