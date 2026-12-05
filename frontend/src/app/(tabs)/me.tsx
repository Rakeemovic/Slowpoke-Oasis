import { useState } from "react";

import { auth } from "@/api/endpoints";
import { useAuth } from "@/auth/auth-context";
import { CreateHouseholdCard } from "@/components/create-household-card";
import { ErrorMessage } from "@/components/error-message";
import { FormField } from "@/components/form-field";
import { GameTermsCard } from "@/components/game-terms-card";
import { ReviewDayCard } from "@/components/review-day-card";
import { Screen } from "@/components/screen";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Text } from "@/components/ui/text";
import { errorMessage } from "@/lib/errors";

/** Everything about the signed-in person: households, the weekly review day, the wording, the password and signing out. */
export default function MeScreen() {
  const { signOut } = useAuth();
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [error, setError] = useState<string>();
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);

  async function submit() {
    setBusy(true);
    setError(undefined);
    setDone(false);
    try {
      await auth.changePassword(currentPassword, newPassword);
      setCurrentPassword("");
      setNewPassword("");
      setDone(true);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Screen>
      <CreateHouseholdCard />
      <ReviewDayCard />
      <GameTermsCard />
      <Card>
        <CardHeader>
          <CardTitle>Change password</CardTitle>
          <CardDescription>Your recovery code stays the same.</CardDescription>
        </CardHeader>
        <CardContent className="gap-4">
          <FormField
            label="Current password"
            value={currentPassword}
            onChangeText={setCurrentPassword}
            secureTextEntry
            autoComplete="current-password"
          />
          <FormField
            label="New password"
            value={newPassword}
            onChangeText={setNewPassword}
            secureTextEntry
            autoComplete="new-password"
            onSubmitEditing={submit}
          />
          <ErrorMessage message={error} />
          {done && <Text role="status">Password changed. Your other devices have been signed out.</Text>}
          <Button onPress={submit} disabled={busy || !currentPassword || !newPassword}>
            <Text>{busy ? "Saving…" : "Change password"}</Text>
          </Button>
        </CardContent>
      </Card>
      <Button variant="outline" onPress={signOut}>
        <Text>Sign out</Text>
      </Button>
    </Screen>
  );
}
