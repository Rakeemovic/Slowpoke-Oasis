import { Search } from "lucide-react-native";

import { EmptyState } from "@/components/empty-state";
import { Screen } from "@/components/screen";

/** Search across the whole app. Bookings come first. */
export default function SearchScreen() {
  return (
    <Screen>
      <EmptyState icon={Search} title="Search is coming" text="Soon you can find your bookings across all ledgers here." />
    </Screen>
  );
}
