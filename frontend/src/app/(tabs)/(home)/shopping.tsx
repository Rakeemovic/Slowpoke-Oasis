import { ShoppingBasket } from "lucide-react-native";

import { ModulePlaceholder } from "@/components/module-placeholder";

/** The Shopping module; a placeholder until shopping lists exist. */
export default function ShoppingScreen() {
  return (
    <ModulePlaceholder
      module="shopping"
      icon={ShoppingBasket}
      title="Shopping"
      text="Shared shopping lists: add items, tick them off in the shop and see what is still missing."
    />
  );
}
