import { Redirect } from "expo-router";

/**
 * The "+" tab never shows a screen of its own: its button opens the capture
 * sheet. The route only exists because every tab needs one; opening its
 * address directly leads home.
 */
export default function AddRoute() {
  return <Redirect href="/" />;
}
