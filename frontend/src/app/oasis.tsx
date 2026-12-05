import { TreePalm } from "lucide-react-native";

import { ModulePlaceholder } from "@/components/module-placeholder";
import { useLexicon } from "@/lib/lexicon";

/** The Oasis module; a placeholder until the game world exists. */
export default function OasisScreen() {
  const { t } = useLexicon();
  return (
    <ModulePlaceholder
      module="oasis"
      icon={TreePalm}
      title={t("oasis")}
      text={`It grows with everything you finish. Your rewards, shared goals and the ${t("findsShelf").toLowerCase()} will live here.`}
    />
  );
}
