import { ThemeToggle } from "@/components/theme-toggle";

/**
 * The header of every stack in the app: flat, in the page colour, with the
 * display font and the scheme toggle. The content, not the chrome, stands out.
 */
export const HEADER_OPTIONS = {
  headerRight: () => <ThemeToggle />,
  headerShadowVisible: false,
  headerTitleStyle: { fontFamily: "Nunito_800ExtraBold" },
  headerBackButtonDisplayMode: "minimal",
} as const;
