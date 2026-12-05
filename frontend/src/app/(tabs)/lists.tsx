import { ListChecks } from "lucide-react-native";

import { EmptyState } from "@/components/empty-state";
import { Screen } from "@/components/screen";
import { useLexicon } from "@/lib/lexicon";

/** Every list across the modules in one place. Filled once those modules exist. */
export default function ListsScreen() {
  const { t } = useLexicon();
  return (
    <Screen>
      <EmptyState
        icon={ListChecks}
        title="All your lists in one place"
        text={`Shopping lists, today's ${t("quests").toLowerCase()}, the ${t("guild").toLowerCase()} board and routines will show up here, so you can jump straight in.`}
      />
    </Screen>
  );
}
