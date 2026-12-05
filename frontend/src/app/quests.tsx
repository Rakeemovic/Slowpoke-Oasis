import { Swords } from "lucide-react-native";

import { ModulePlaceholder } from "@/components/module-placeholder";
import { useLexicon } from "@/lib/lexicon";

/** The Quests module; a placeholder until the task module exists. */
export default function QuestsScreen() {
  const { t } = useLexicon();
  return (
    <ModulePlaceholder
      module="quests"
      icon={Swords}
      title={t("quests")}
      text={`Plan your day around three ${t("mainQuests").toLowerCase()}, break big ones into small steps and earn ${t("coins").toLowerCase()} for what you finish.`}
    />
  );
}
