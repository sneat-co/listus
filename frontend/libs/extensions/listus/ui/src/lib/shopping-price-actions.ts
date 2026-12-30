import type {
  IListDbo,
  IListItemBrief,
} from '@sneat/extension-listus-contract';
import type { Observable } from 'rxjs';

export interface ShoppingPrice {
  readonly currency?: string;
  readonly regularUnitPriceMinor?: number;
}

export type ShoppingItemSnapshot = Omit<IListItemBrief, 'quantity'> &
  ShoppingPrice & {
    readonly quantity?: IListItemBrief['quantity'] | number;
    readonly unit?: string;
    readonly createdAt?:
      string | { readonly seconds: number; readonly nanoseconds: number };
  };

interface ShoppingKey {
  readonly spaceID: string;
  readonly listID: string;
}

export interface ShoppingPriceEditRequest extends ShoppingKey {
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

export interface CurrencyTotal {
  readonly currency: string;
  readonly amountMinor: number;
}

// Optional Listus service capability lets hosts using the released base
// contract continue to provide it without coupling the UI to the runtime.
export interface ShoppingPriceActions {
  readonly shoppingPrices: {
    estimateShoppingList(
      key: ShoppingKey,
      list: IListDbo,
    ):
      | {
          readonly totals: readonly CurrencyTotal[];
          readonly unpricedCount: number;
          readonly unavailableCurrencies: readonly string[];
        }
      | undefined;
    estimateShoppingLine(item: ShoppingItemSnapshot): CurrencyTotal | undefined;
    formatShoppingMoney(total: CurrencyTotal): string;
    hasAmbiguousShoppingPriceComma?(amount: string): boolean;
    parseShoppingPrice(
      amount: string,
      currency: string,
    ): ShoppingPrice | undefined;
    shoppingPriceInput(price: ShoppingPrice): string;
    shoppingQuantity(item: ShoppingItemSnapshot): number;
    shoppingUnit(item: ShoppingItemSnapshot): string;
  };
  saveShoppingPrice(request: ShoppingPriceEditRequest): Observable<void | 'superseded' | 'item-removed'>;
}
