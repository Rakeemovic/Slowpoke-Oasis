import { View } from "react-native";

import type { Dimension, Product, ProductInput, Shop } from "@/api/types";
import { ChoicePicker } from "@/components/choice-picker";
import { FormField } from "@/components/form-field";
import { Label } from "@/components/ui/label";
import { BASE_UNIT, UNITS, toBaseAmount } from "@/lib/catalog";
import { centsToAmountInput, parseAmountToCents } from "@/lib/money";

export interface PackageValues {
  /** Empty: the article's name. */
  name: string;
  size: string;
  unit: string;
  price: string;
  /** Empty for none. */
  shopId: string;
}

export function packageValues(product?: Product, dimension?: Dimension): PackageValues {
  return {
    name: product?.name ?? "",
    size: product ? String(product.package_amount) : "",
    unit: dimension ? BASE_UNIT[dimension] : "",
    price: product?.price_cents != null ? centsToAmountInput(product.price_cents) : "",
    shopId: product?.shop_id ?? "",
  };
}

/** The values as a product with its dimension, or the problem to show (rule C7). */
export function readPackage(values: PackageValues): { product: ProductInput; dimension: Dimension } | { problem: string } {
  const unit = UNITS.find((u) => u.unit === values.unit);
  if (!unit) {
    return { problem: "Pick a unit for the package size." };
  }
  const amount = toBaseAmount(values.size, values.unit);
  if (amount === null) {
    return { problem: `Enter a package size like 500 g or 1.5 l (whole ${BASE_UNIT[unit.dimension]}).` };
  }
  const typed = values.price.trim();
  // parseAmountToCents refuses zero, but a free sample is a valid price.
  const price = typed === "" ? null : /^0+([.,]0{1,2})?$/.test(typed) ? 0 : parseAmountToCents(typed);
  if (typed !== "" && price === null) {
    return { problem: "Enter the price like 1.29, or leave it empty if you don't know it." };
  }
  return {
    dimension: unit.dimension,
    product: {
      name: values.name.trim(),
      package_amount: amount,
      price_cents: price,
      shop_id: values.shopId,
    },
  };
}

/**
 * A product's package: optional name, size with unit, price and shop (rules
 * C6, C7, C10). With a `dimension` (an existing article), only its units are
 * offered. An empty price is unknown.
 */
export function PackageFields({
  values,
  onChange,
  shops,
  dimension,
  withName = false,
}: {
  values: PackageValues;
  onChange: (values: PackageValues) => void;
  shops: Shop[];
  dimension?: Dimension;
  withName?: boolean;
}) {
  const units = UNITS.filter((u) => !dimension || u.dimension === dimension);
  const offered = shops.filter((s) => !s.archived || s.id === values.shopId);

  return (
    <View className="gap-4">
      {withName && (
        <FormField
          label="Package name (optional)"
          hint="Leave empty to use the article's name, e.g. for a brand."
          value={values.name}
          onChangeText={(name) => onChange({ ...values, name })}
          maxLength={50}
        />
      )}
      <FormField
        label="Package size"
        value={values.size}
        onChangeText={(size) => onChange({ ...values, size })}
        keyboardType="decimal-pad"
        placeholder="e.g. 500"
      />
      <View className="gap-2">
        <Label>Unit</Label>
        <ChoicePicker
          choices={units.map((u) => ({ id: u.unit, label: u.unit }))}
          selected={values.unit}
          onSelect={(unit) => onChange({ ...values, unit })}
          emptyText=""
        />
      </View>
      <FormField
        label="Price (optional)"
        value={values.price}
        onChangeText={(price) => onChange({ ...values, price })}
        keyboardType="decimal-pad"
        placeholder="e.g. 1.29"
      />
      {offered.length > 0 && (
        <View className="gap-2">
          <Label>Shop</Label>
          <ChoicePicker
            choices={offered.map((s) => ({ id: s.id, label: s.name }))}
            selected={values.shopId}
            onSelect={(id) => onChange({ ...values, shopId: id === values.shopId ? "" : id })}
            emptyText=""
          />
        </View>
      )}
    </View>
  );
}
