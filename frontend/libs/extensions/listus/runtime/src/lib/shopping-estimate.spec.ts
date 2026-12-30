import {
  estimateShoppingLine,
  estimateShoppingList,
  formatShoppingMoney,
  parseShoppingPrice,
  shoppingPriceInput,
  ShoppingEstimateItem,
} from './shopping-estimate';

const key = { spaceID: 'family', listID: 'buy!groceries' };
const item = (
  currency: string,
  regularUnitPriceMinor: number,
  quantity?: number,
): ShoppingEstimateItem => ({ currency, regularUnitPriceMinor, quantity });

describe('shopping price estimate', () => {
  it('gives approximately €4.50 for two at €2.25', () => {
    const milk = item('EUR', 225, 2);
    expect(estimateShoppingLine(milk)).toEqual({
      currency: 'EUR',
      amountMinor: 450,
    });
    const basket = estimateShoppingList(key, { type: 'buy', items: [milk] });
    expect(basket).toEqual({
      ...key,
      unpricedCount: 0,
      totals: [{ currency: 'EUR', amountMinor: 450 }],
      unavailableCurrencies: [],
    });
    expect(basket && formatShoppingMoney(basket.totals[0], 'en-IE')).toBe(
      '€4.50',
    );
  });

  it('rounds each line half up and counts unknown prices separately from zero', () => {
    const basket = estimateShoppingList(key, {
      type: 'buy',
      items: [
        item('EUR', 225, 2),
        item('EUR', 1, 0.5),
        item('EUR', 1, 0.49),
        { ...item('EUR', 100, 1), status: 'done' },
        item('GBP', 100, 0),
        item('USD', 0),
        item('USD', 0, Number.NaN),
        item('USD', 0, Infinity),
        item('USD', 0, -0.5),
        item('ZZZ', 100, 1),
        {},
        { currency: 'EUR' },
      ],
    });
    expect(basket).toEqual({
      ...key,
      unpricedCount: 6,
      totals: [
        { currency: 'EUR', amountMinor: 451 },
        { currency: 'GBP', amountMinor: 100 },
        { currency: 'USD', amountMinor: 0 },
      ],
      unavailableCurrencies: [],
    });
    expect(estimateShoppingLine(item('EUR', 125, 4e-3))?.amountMinor).toBe(1);
    expect(
      estimateShoppingLine({
        ...item('EUR', 225),
        quantity: { value: 2, unit: 'L' },
      })?.amountMinor,
    ).toBe(450);
  });

  it('omits overflowing currencies and preserves the remaining exact totals', () => {
    const max = Number.MAX_SAFE_INTEGER;
    const basket = estimateShoppingList(key, {
      type: 'buy',
      items: [
        item('EUR', max, 1),
        item('EUR', 1, 1),
        item('GBP', max, Number.MAX_VALUE),
        item('USD', max, 2),
        item('CAD', 225, 2),
      ],
    });
    expect(basket).toEqual({
      ...key,
      unpricedCount: 0,
      totals: [{ currency: 'CAD', amountMinor: 450 }],
      unavailableCurrencies: ['EUR', 'GBP', 'USD'],
    });
    expect(
      formatShoppingMoney({ currency: 'EUR', amountMinor: max }, 'en-IE'),
    ).toBe('€90,071,992,547,409.91');
    expect(
      estimateShoppingList({ ...key, listID: 'do!tasks' }, { type: 'buy' }),
    ).toBeUndefined();
    expect(
      estimateShoppingList(
        { ...key, listID: 'buy!groceries!' },
        { type: 'buy' },
      ),
    ).toBeUndefined();
    expect(estimateShoppingList(key, { type: 'do' })).toBeUndefined();
  });

  it('parses decimal input directly into exact minor units according to the currency', () => {
    expect(parseShoppingPrice('2,25', ' eur ')).toEqual({
      currency: 'EUR',
      regularUnitPriceMinor: 225,
    });
    expect(parseShoppingPrice('0', 'EUR')).toEqual({
      currency: 'EUR',
      regularUnitPriceMinor: 0,
    });
    expect(parseShoppingPrice('100', 'JPY')).toEqual({
      currency: 'JPY',
      regularUnitPriceMinor: 100,
    });
    expect(parseShoppingPrice('1.234', 'KWD')).toEqual({
      currency: 'KWD',
      regularUnitPriceMinor: 1234,
    });
    expect(parseShoppingPrice('100.1', 'JPY')).toBeUndefined();
    expect(parseShoppingPrice('90071992547409.92', 'EUR')).toBeUndefined();
    expect(parseShoppingPrice('1.00', 'ZZZ')).toBeUndefined();
    expect(shoppingPriceInput(item('EUR', 0))).toBe('0.00');
    expect(shoppingPriceInput(item('JPY', 100))).toBe('100');
  });
});
