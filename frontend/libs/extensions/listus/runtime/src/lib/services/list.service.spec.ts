import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { Firestore } from 'firebase/firestore';
import { firstValueFrom, of } from 'rxjs';
import type { ShoppingPriceEditRequest } from '../shopping-estimate';
import { ListService } from './list.service';

vi.mock('firebase/firestore');

describe('ListService', () => {
  it('reads a short list ID from the canonical typed document ID', () => {
    TestBed.configureTestingModule({
      providers: [
        ListService,
        { provide: Firestore, useValue: {} },
        { provide: SneatApiService, useValue: {} },
      ],
    });
    const service = TestBed.inject(ListService);
    const docRef = {};
    const listDocRef = vi.fn(() => docRef);
    const getByDocRef = vi.fn(() =>
      of({ dbo: { type: 'buy', title: 'Groceries', items: [] } }),
    );
    Object.assign(service as unknown as Record<string, unknown>, {
      listDocRef,
      sfs: { getByDocRef },
    });

    service.getListById({ id: 'household-1' }, 'buy', 'groceries').subscribe();

    expect(listDocRef).toHaveBeenCalledWith('household-1', 'buy!groceries');
    expect(getByDocRef).toHaveBeenCalledWith(docRef);
  });

  it('creates a list and returns its short route ID and brief', () => {
    const post = vi.fn(() => of({ id: 'do!x7' }));
    TestBed.configureTestingModule({
      providers: [
        ListService,
        { provide: Firestore, useValue: {} },
        { provide: SneatApiService, useValue: { post } },
      ],
    });
    const service = TestBed.inject(ListService);
    let created: unknown;
    service
      .createList({ spaceID: 's1', type: 'do', title: 'Sprint' })
      .subscribe((list) => (created = list));
    expect(post).toHaveBeenCalledWith('listus/create_list', {
      spaceID: 's1',
      type: 'do',
      title: 'Sprint',
    });
    expect(created).toEqual({
      id: 'x7',
      type: 'do',
      brief: { type: 'do', title: 'Sprint' },
    });
  });

  describe('shopping price acknowledgments', () => {
    const price = { currency: 'EUR', regularUnitPriceMinor: 225 };
    const request: ShoppingPriceEditRequest = {
      spaceID: 's1',
      listID: 'buy!groceries',
      requestID: 'request-1',
      priceEdit: {
        itemID: 'milk',
        expected: { createdAtMS: 0, quantity: 2, unit: 'L' },
        price,
      },
    };
    const savedItem = { id: 'milk', ...price };
    const receipt = { alreadyApplied: { resultIDs: ['milk'] } };
    const post = vi.fn();

    beforeEach(() => {
      post.mockReset();
      TestBed.configureTestingModule({
        providers: [
          ListService,
          { provide: Firestore, useValue: {} },
          { provide: SneatApiService, useValue: { post } },
        ],
      });
    });

    it.each([
      { response: { items: [savedItem] }, outcome: undefined },
      { response: { ...receipt, items: [savedItem] }, outcome: undefined },
      { response: { ...receipt, items: [{ ...savedItem, regularUnitPriceMinor: 0 }] }, outcome: 'superseded' },
      { response: { ...receipt, items: [{ ...savedItem, currency: 'USD' }] }, outcome: 'superseded' },
      { response: { ...receipt, items: [{ id: 'milk' }] }, outcome: 'superseded' },
      { response: { ...receipt, items: [{ id: 'bread' }] }, outcome: 'item-removed' },
      { response: receipt, outcome: 'item-removed' },
    ])('reports $outcome without modifying the current item or sending another request', async ({ response, outcome }) => {
      post.mockReturnValueOnce(of(response));
      const service = TestBed.inject(ListService);
      await expect(firstValueFrom(service.saveShoppingPrice(request))).resolves.toBe(outcome);
      expect(post).toHaveBeenCalledExactlyOnceWith('listus/list_items_create', request);
    });

    it('requires an item or a confirmed replay', async () => {
      post.mockReturnValueOnce(of({ items: [] }));
      const service = TestBed.inject(ListService);
      await expect(firstValueFrom(service.saveShoppingPrice(request))).rejects.toThrow('The shopping price was not saved');
    });
  });

  it('fails when the create response has no list id', () => {
    TestBed.configureTestingModule({
      providers: [
        ListService,
        { provide: Firestore, useValue: {} },
        { provide: SneatApiService, useValue: { post: () => of({}) } },
      ],
    });
    const service = TestBed.inject(ListService);
    let error: unknown;
    service
      .createList({ spaceID: 's1', type: 'do', title: 'Sprint' })
      .subscribe({ error: (e) => (error = e) });
    expect(String(error)).toContain('no list id');
  });
});
