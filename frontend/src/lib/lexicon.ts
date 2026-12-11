import { useCallback, useSyncExternalStore } from "react";

import { readDeviceValue, storeDeviceValue } from "@/lib/device-storage";

/**
 * Brand terms of the app's game world, each with a plain neutral variant.
 *
 * UI texts normally live directly in the code. Brand terms are the deliberate
 * exception: people who do not want the game world can switch to neutral mode,
 * so every screen must read these words from here instead of writing them out.
 * Words that are the same in both modes (like "Level") do not belong here.
 */
const TERMS = {
  oasis: { game: "Oasis", neutral: "Home" },
  guild: { game: "Guild", neutral: "Household" },
  quest: { game: "Quest", neutral: "Task" },
  quests: { game: "Quests", neutral: "Tasks" },
  mainQuest: { game: "Main quest", neutral: "Top task" },
  mainQuests: { game: "Main quests", neutral: "Top tasks" },
  warden: { game: "Warden", neutral: "Big task" },
  doors: { game: "Doors", neutral: "Today's tasks" },
  doorChoice: { game: "Door choice", neutral: "Pick today's tasks" },
  sideChamber: { game: "Side chamber", neutral: "Quick task" },
  sideChambers: { game: "Side chambers", neutral: "Quick tasks" },
  freeDoor: { game: "Free door", neutral: "Free slot" },
  restWeek: { game: "Resting at the oasis this week", neutral: "Taking a break this week" },
  coins: { game: "Coins", neutral: "Points" },
  xp: { game: "XP", neutral: "Points earned" },
  floor: { game: "Floor", neutral: "Level" },
  layer: { game: "Layer", neutral: "Stage" },
  // The five layers of the dungeon, by level (rule G6).
  layer1: { game: "Sand Vaults", neutral: "Stage 1" },
  layer2: { game: "Crystal Grottos", neutral: "Stage 2" },
  layer3: { game: "Sunken City", neutral: "Stage 3" },
  layer4: { game: "Star Maw", neutral: "Stage 4" },
  layer5: { game: "The Deep", neutral: "Stage 5" },
  character: { game: "Character", neutral: "Progress" },
  // The guild card of each layer (#66).
  card1: { game: "Copper", neutral: "Bronze" },
  card2: { game: "Silver", neutral: "Silver" },
  card3: { game: "Gold", neutral: "Gold" },
  card4: { game: "Mithril", neutral: "Platinum" },
  card5: { game: "Stars", neutral: "Diamond" },
  // The six attributes (decided in #61).
  strength: { game: "Strength", neutral: "Body" },
  dexterity: { game: "Dexterity", neutral: "Hands" },
  constitution: { game: "Constitution", neutral: "Health" },
  intelligence: { game: "Intelligence", neutral: "Mind" },
  wisdom: { game: "Wisdom", neutral: "Insight" },
  charisma: { game: "Charisma", neutral: "People" },
  waypoint: { game: "Waypoint", neutral: "Milestone" },
  teahouse: { game: "Teahouse", neutral: "Rewards" },
  // The three courses of the teahouse (#65).
  tea: { game: "Tea", neutral: "Small treats" },
  meal: { game: "Meal", neutral: "Treats" },
  sweets: { game: "Sweets", neutral: "Big treats" },
  findsShelf: { game: "Finds shelf", neutral: "Achievements" },
  campfire: { game: "Campfire", neutral: "Weekly check-in" },
  weeklyRest: { game: "Weekly rest", neutral: "Weekly check-in" },
  homecoming: { game: "Homecoming", neutral: "Week complete" },
  weeklyPath: { game: "Weekly path", neutral: "This week's intentions" },
  guildChest: { game: "Guild chest", neutral: "Household fund" },
  sharedJourney: { game: "Shared journey", neutral: "Household goals" },
  guildCard: { game: "Guild card", neutral: "Household card" },
  cistern: { game: "Cistern", neutral: "Money" },
  market: { game: "Market", neutral: "Shopping" },
  giftADate: { game: "Gift a date", neutral: "Say thanks" },
} as const satisfies Record<string, Record<LexiconMode, string>>;

export type LexiconMode = "game" | "neutral";
export type TermKey = keyof typeof TERMS;

/** The word for a brand term in the given mode. */
export function term(key: TermKey, mode: LexiconMode): string {
  return TERMS[key][mode];
}

// The mode is a setting of this device. Game terms apply unless the user chose
// neutral mode, also when storage is blocked.
const KEY = "lexicon-mode";
let currentMode: LexiconMode = readDeviceValue(KEY) === "neutral" ? "neutral" : "game";
const listeners = new Set<() => void>();

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function getMode(): LexiconMode {
  return currentMode;
}

/** Switches between game terms and neutral terms on this device; open screens update at once. */
export function chooseLexiconMode(mode: LexiconMode): void {
  currentMode = mode;
  storeDeviceValue(KEY, mode);
  listeners.forEach((listener) => listener());
}

/**
 * The current mode and a lookup for brand terms. Screens re-render when the
 * mode changes, e.g. `const { t } = useLexicon(); <Text>{t("quests")}</Text>`.
 */
export function useLexicon(): { mode: LexiconMode; t: (key: TermKey) => string } {
  const mode = useSyncExternalStore(subscribe, getMode, getMode);
  const t = useCallback((key: TermKey) => term(key, mode), [mode]);
  return { mode, t };
}
