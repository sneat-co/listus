import { currencyExponents } from './shopping-currency-exponents';

export interface ShoppingPrice {
  readonly currency?: string;
  readonly regularUnitPriceMinor?: number;
}

export interface ShoppingEstimateItem extends ShoppingPrice {
  readonly status?: string;
  readonly isDone?: boolean;
  readonly quantity?:
    number | { readonly value: number; readonly unit: string };
  readonly unit?: string;
}

export interface ShoppingListKey {
  readonly spaceID: string;
  readonly listID: string;
}

export interface ShoppingCurrencyTotal {
  readonly currency: string;
  readonly amountMinor: number;
}

export interface ShoppingListEstimate extends ShoppingListKey {
  readonly totals: readonly ShoppingCurrencyTotal[];
  readonly unpricedCount: number;
  readonly unavailableCurrencies: readonly string[];
}

export const shoppingQuantity = (item: ShoppingEstimateItem): number =>
  typeof item.quantity === 'object'
    ? item.quantity.value
    : (item.quantity ?? 0);

export const shoppingUnit = (item: ShoppingEstimateItem): string =>
  typeof item.quantity === 'object' ? item.quantity.unit : (item.unit ?? '');

function estimateLine(
  item: ShoppingEstimateItem,
): ShoppingCurrencyTotal | string | undefined {
  const { currency, regularUnitPriceMinor: price } = item;
  const quantity = shoppingQuantity(item);
  if (
    !currency ||
    shoppingCurrencyExponent(currency) === undefined ||
    price === undefined ||
    !Number.isSafeInteger(price) ||
    price < 0 ||
    !Number.isFinite(quantity) ||
    quantity < 0
  ) {
    return undefined;
  }

  // The number describes a decimal quantity on the list. Use its shortest
  // round-trip representation and round half up once at the line boundary.
  const [mantissa, exponent = '0'] = (quantity || 1).toString().split('e');
  const [whole, fraction = ''] = mantissa.split('.');
  const places = fraction.length - Number(exponent);
  const numerator = BigInt(whole + fraction) * BigInt(price);
  const denominator = 10n ** BigInt(Math.max(0, places));
  const amount =
    places < 0
      ? numerator * 10n ** BigInt(-places)
      : (numerator * 2n + denominator) / (denominator * 2n);
  return amount <= BigInt(Number.MAX_SAFE_INTEGER)
    ? { currency, amountMinor: Number(amount) }
    : currency;
}

/** Projects the complete, current list snapshot supplied by an authorized caller. */
export function estimateShoppingList(
  key: ShoppingListKey,
  list: {
    readonly type: string;
    readonly items?: readonly ShoppingEstimateItem[];
  },
): ShoppingListEstimate | undefined {
  if (
    !key.spaceID.trim() ||
    !/^buy![^!]+$/.test(key.listID) ||
    key.listID.trim() !== key.listID ||
    list.type !== 'buy'
  ) {
    return undefined;
  }
  const totals = new Map<string, number>();
  const unavailable = new Set<string>();
  let unpricedCount = 0;
  for (const item of list.items ?? []) {
    if (item?.status === 'done' || item?.isDone) {
      continue;
    }
    const line = item ? estimateLine(item) : undefined;
    if (!line) {
      unpricedCount++;
    } else if (typeof line === 'string') {
      unavailable.add(line);
    } else {
      const current = totals.get(line.currency) ?? 0;
      if (current > Number.MAX_SAFE_INTEGER - line.amountMinor) {
        unavailable.add(line.currency);
      } else {
        totals.set(line.currency, current + line.amountMinor);
      }
    }
  }
  return {
    spaceID: key.spaceID,
    listID: key.listID,
    unpricedCount,
    totals: [...totals.keys()]
      .sort()
      .filter((currency) => !unavailable.has(currency))
      .map((currency) => ({
        currency,
        amountMinor: totals.get(currency) ?? 0,
      })),
    unavailableCurrencies: [...unavailable].sort(),
  };
}

export function estimateShoppingLine(
  item: ShoppingEstimateItem,
): ShoppingCurrencyTotal | undefined {
  const line = estimateLine(item);
  return typeof line === 'object' ? line : undefined;
}

/** Pinned ISO 4217 scale used for stored prices in both client and server. */
export function shoppingCurrencyExponent(code: string): number | undefined {
  return Object.prototype.hasOwnProperty.call(currencyExponents, code)
    ? currencyExponents[code as keyof typeof currencyExponents]
    : undefined;
}

export function formatShoppingMoney(
  total: ShoppingCurrencyTotal,
  locale?: string,
): string {
  const places = shoppingCurrencyExponent(total.currency);
  if (places === undefined) {
    return '';
  }
  const formatter = new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: total.currency,
    minimumFractionDigits: places,
    maximumFractionDigits: places,
  });
  const power = 10n ** BigInt(places);
  const minor = BigInt(total.amountMinor);
  const fraction = String(minor % power).padStart(places, '0');
  const localDigit = new Intl.NumberFormat(locale, { useGrouping: false });
  return formatter
    .formatToParts(minor / power)
    .map((part) =>
      part.type === 'fraction'
        ? fraction.replace(/\d/g, (digit) => localDigit.format(Number(digit)))
        : part.value,
    )
    .join('');
}

export function shoppingPriceInput(price: ShoppingPrice): string {
  const places = shoppingCurrencyExponent(price.currency ?? '');
  if (places === undefined || price.regularUnitPriceMinor === undefined) {
    return '';
  }
  const digits = String(price.regularUnitPriceMinor).padStart(places + 1, '0');
  return places
    ? `${digits.slice(0, -places)}.${digits.slice(-places)}`
    : digits;
}

export function parseShoppingPrice(
  amount: string,
  code: string,
): ShoppingPrice | undefined {
  const currency = code.trim().toUpperCase();
  const places = shoppingCurrencyExponent(currency);
  if (places === undefined || hasAmbiguousShoppingPriceComma(amount)) {
    return undefined;
  }
  const parts = /^(\d+)(?:[.,](\d+))?$/.exec(amount.trim());
  if (!parts || (parts[2]?.length ?? 0) > places) {
    return undefined;
  }
  const minor = Number(parts[1] + (parts[2] ?? '').padEnd(places, '0'));
  return Number.isSafeInteger(minor)
    ? { currency, regularUnitPriceMinor: minor }
    : undefined;
}

/** A decimal comma and a thousands separator look the same in this form. */
export function hasAmbiguousShoppingPriceComma(amount: string): boolean {
  return /^\d+,\d{3}$/.test(amount.trim());
}

export interface ShoppingPriceEditRequest extends ShoppingListKey {
  readonly requestID: string;
  readonly priceEdit: {
    readonly itemID: string;
    readonly expected: ShoppingPrice & {
      readonly createdAtMS: number;
      readonly quantity: number;
      readonly unit: string;
    };
    readonly price: ShoppingPrice;
  };
}

/** Outcome of a saved request whose item has since changed. */
export type ShoppingPriceSaveOutcome = void | 'superseded' | 'item-removed';
