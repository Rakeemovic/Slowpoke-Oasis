import { useState } from "react";
import { toast } from "sonner-native";

import { households } from "@/api/endpoints";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Text } from "@/components/ui/text";
import { errorMessage } from "@/lib/errors";
import { useLexicon } from "@/lib/lexicon";

/**
 * Creates a household with its shared ledger. It lives under Me, as creating
 * one is rare; the new ledger then shows up in the ledger switch in Money.
 */
export function CreateHouseholdCard() {
  const { t } = useLexicon();
  const household = t("guild");
  const [name, setName] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  async function submit() {
    setBusy(true);
    setError(undefined);
    try {
      await households.create(name.trim());
      toast.success(`${household} “${name.trim()}” created`);
      setName("");
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{`New ${household.toLowerCase()}`}</CardTitle>
        <CardDescription>{`A ${household.toLowerCase()} shares one ledger with the people you live with. Switch to it in Money.`}</CardDescription>
      </CardHeader>
      <CardContent className="gap-3">
        <FormField
          label={`${household} name`}
          value={name}
          onChangeText={setName}
          placeholder="e.g. Shared flat"
          onSubmitEditing={submit}
        />
        <ErrorMessage message={error} />
        <Button variant="secondary" onPress={submit} disabled={busy || !name.trim()}>
          <Text>{`Create ${household.toLowerCase()}`}</Text>
        </Button>
      </CardContent>
    </Card>
  );
}
