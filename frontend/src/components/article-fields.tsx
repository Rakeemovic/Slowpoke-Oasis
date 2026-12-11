import { View } from "react-native";

import type { Aisle, Article, Category } from "@/api/types";
import { ChoicePicker } from "@/components/choice-picker";
import { FormField } from "@/components/form-field";
import { Label } from "@/components/ui/label";
import { suggestedAisle } from "@/lib/catalog";
import { categoryIcon } from "@/lib/icons";
import { AISLES } from "@/lib/shopping";

export interface ArticleValues {
  name: string;
  /** Empty for none. */
  categoryId: string;
  aisle: Aisle | "";
}

export function articleValues(article?: Article): ArticleValues {
  return { name: article?.name ?? "", categoryId: article?.category_id ?? "", aisle: article?.aisle ?? "" };
}

/**
 * Name, budget category and aisle of an article (rules C1, C4, C5). Picking a
 * category suggests its aisle while none is chosen; tapping a chosen chip
 * again removes it.
 */
export function ArticleFields({
  values,
  onChange,
  categories,
}: {
  values: ArticleValues;
  onChange: (values: ArticleValues) => void;
  categories: Category[];
}) {
  // Archived categories are not offered, except the one the article keeps (K8).
  const offered = categories.filter((c) => !c.archived || c.id === values.categoryId);

  function pickCategory(id: string) {
    if (id === values.categoryId) {
      onChange({ ...values, categoryId: "" });
      return;
    }
    const name = categories.find((c) => c.id === id)?.name ?? "";
    onChange({ ...values, categoryId: id, aisle: values.aisle || (suggestedAisle(name) ?? "") });
  }

  return (
    <View className="gap-4">
      <FormField label="Name" value={values.name} onChangeText={(name) => onChange({ ...values, name })} maxLength={50} />
      <View className="gap-2">
        <Label>Budget category</Label>
        <ChoicePicker
          choices={offered.map((c) => ({ id: c.id, label: c.name, icon: categoryIcon(c.name) }))}
          selected={values.categoryId}
          onSelect={pickCategory}
          emptyText="This ledger has no expense categories."
        />
      </View>
      <View className="gap-2">
        <Label>Aisle</Label>
        <ChoicePicker
          choices={AISLES.map((a) => ({ id: a.value, label: a.label }))}
          selected={values.aisle}
          onSelect={(id) => onChange({ ...values, aisle: id === values.aisle ? "" : (id as Aisle) })}
          emptyText=""
        />
      </View>
    </View>
  );
}
