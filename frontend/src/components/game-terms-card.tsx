import { SwitchRow } from "@/components/switch-row";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { chooseLexiconMode, useLexicon } from "@/lib/lexicon";

/** Switches the game world's terms on or off on this device. Applies right away. */
export function GameTermsCard() {
  const { mode, t } = useLexicon();

  return (
    <Card>
      <CardHeader>
        <CardTitle>Wording</CardTitle>
        <CardDescription>Only on this device.</CardDescription>
      </CardHeader>
      <CardContent>
        <SwitchRow
          label="Game terms"
          description={`For example “${t("quest")}” and “${t("guild")}”. Off uses plain words.`}
          checked={mode === "game"}
          onCheckedChange={(on) => chooseLexiconMode(on ? "game" : "neutral")}
        />
      </CardContent>
    </Card>
  );
}
