import { useState } from "react";

import { KindButton, Segmented } from "@/components/kind-button";
import { moduleHue } from "@/lib/hues";
import type { ShoppingScope } from "@/lib/shopping";

/**
 * Picks one shopping scope (households first, then personal) on top of a
 * screen; hidden with only one scope. Returns the picked scope and the switch.
 */
export function useScopeSwitch(scopes: ShoppingScope[]) {
  const [picked, setPicked] = useState<string>();
  const scope = scopes.find((s) => scopeKey(s) === picked) ?? scopes[0];
  const view =
    scopes.length > 1 ? (
      <Segmented hue={moduleHue("shopping")}>
        {scopes.map((s) => (
          <KindButton key={scopeKey(s)} label={s.name} active={s === scope} onPress={() => setPicked(scopeKey(s))} />
        ))}
      </Segmented>
    ) : null;
  return { scope, key: scopeKey(scope), view };
}

function scopeKey(scope: ShoppingScope): string {
  return scope.householdId ?? "personal";
}
