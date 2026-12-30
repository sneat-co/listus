import { signal, WritableSignal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { provideIonicAngular } from '@ionic/angular';
import { ErrorLogger } from '@sneat/core';
import { IListContext, LISTUS_SERVICE, ListType } from '@sneat/extension-listus-contract';
import { RandomIdService } from '@sneat/random';
import { SpaceComponentBaseParams } from '@sneat/space-components';
import { ISpaceContext } from '@sneat/space-models';
import { SpaceService } from '@sneat/space-services';
import { addIcons } from 'ionicons';
import { add, bagAddOutline, trashOutline } from 'ionicons/icons';
import { NEVER, Observable, of, Subject } from 'rxjs';
import { vi } from 'vitest';
import { IListItemWithUiState } from './list-item-with-ui-state';
import { ListPageComponent } from './list-page.component';

describe('ListPageComponent', () => {
  it('renders the basket for a loaded buy list and hides unhelpful counts', () => {
    addIcons({ add, 'bag-add-outline': bagAddOutline, 'trash-outline': trashOutline });
    const estimateShoppingList = vi.fn();
    const formatShoppingMoney = ({ currency, amountMinor }: { currency: string; amountMinor: number }) =>
      new Intl.NumberFormat('en-IE', { style: 'currency', currency }).format(amountMinor / 100);
    const errorLogger = { logError: vi.fn(), logErrorHandler: () => vi.fn() };
    TestBed.configureTestingModule({
      imports: [ListPageComponent],
      providers: [
        provideIonicAngular({ animated: false }),
        provideNoopAnimations(),
        provideRouter([]),
        { provide: ActivatedRoute, useValue: { paramMap: NEVER, snapshot: { queryParamMap: convertToParamMap({}) } } },
        { provide: ErrorLogger, useValue: errorLogger },
        { provide: LISTUS_SERVICE, useValue: { shoppingPrices: { estimateShoppingList, formatShoppingMoney } } },
      ],
    });
    TestBed.overrideProvider(SpaceService, { useValue: {} });
    TestBed.overrideProvider(RandomIdService, { useValue: { newRandomId: () => 'synthetic-id' } });
    TestBed.overrideProvider(SpaceComponentBaseParams, { useValue: {
      errorLogger, userService: { userChanged: NEVER },
      loggerFactory: { getLogger: () => console },
      preloader: { markAsPreloaded: () => undefined },
    } });
    const fixture = TestBed.createComponent(ListPageComponent);
    const page = fixture.componentInstance as unknown as {
      $listType: WritableSignal<ListType>;
      setList(list: IListContext): void;
    };
    page.$listType.set('buy');
    const root = fixture.nativeElement as HTMLElement;
    const show = (estimate: unknown, type: ListType = 'buy') => {
      estimateShoppingList.mockReturnValue(estimate);
      const dbo = { type, title: 'Groceries', items: [] };
      page.setList({ id: 'groceries', space: { id: 'family-1' }, brief: dbo, dbo } as unknown as IListContext);
      fixture.detectChanges();
      return root.querySelector('.basket-estimate');
    };
    expect(show({ totals: [], unpricedCount: 12, unavailableCurrencies: [] })).toBeNull();
    const mixed = show({ totals: [{ currency: 'EUR', amountMinor: 450 }, { currency: 'GBP', amountMinor: 180 }], unpricedCount: 1, unavailableCurrencies: ['USD'] });
    expect(mixed?.textContent).toContain('≈ €4.50');
    expect(mixed?.textContent).toContain('≈ £1.80');
    expect(mixed?.textContent).toContain('1 unpriced');
    expect(mixed?.textContent).toContain('USD estimate unavailable');
    expect(estimateShoppingList).toHaveBeenLastCalledWith({ spaceID: 'family-1', listID: 'buy!groceries' }, expect.objectContaining({ type: 'buy' }));
    const free = show({ totals: [{ currency: 'EUR', amountMinor: 0 }], unpricedCount: 0, unavailableCurrencies: [] });
    expect(free?.textContent).toContain('≈ €0.00');
    expect(free?.textContent).not.toContain('unpriced');
    expect(show({ totals: [], unpricedCount: 0, unavailableCurrencies: ['IQD'] })?.textContent).toContain('IQD estimate unavailable');
    expect(show({ totals: [], unpricedCount: 12, unavailableCurrencies: ['EUR'] }, 'do')).toBeNull();
  });
  it('keeps a completing active item rendered until the save resolves', () => {
    const oldItem = {
      brief: { id: 'milk', status: undefined },
      state: {},
    } as IListItemWithUiState;
    const savingItem = {
      brief: { ...oldItem.brief, status: 'done' },
      state: { isChangingIsDone: true },
    } as IListItemWithUiState;
    const savedItem = {
      brief: savingItem.brief,
      state: { isChangingIsDone: false },
    } as IListItemWithUiState;
    const page = Object.create(ListPageComponent.prototype) as {
      allListItems: WritableSignal<IListItemWithUiState[] | undefined>;
      listItems: WritableSignal<IListItemWithUiState[] | undefined>;
      $listType: WritableSignal<undefined>;
      doneFilter: WritableSignal<'all' | 'active' | 'completed' | undefined>;
      isHideWatched: WritableSignal<boolean>;
      addingItems: IListItemWithUiState[];
      itemChanged(changedItem: {
        old: IListItemWithUiState;
        new: IListItemWithUiState;
      }): void;
    };
    page.allListItems = signal([oldItem]);
    page.listItems = signal([oldItem]);
    page.$listType = signal(undefined);
    page.doneFilter = signal('active');
    page.isHideWatched = signal(false);
    page.addingItems = [];

    page.itemChanged({ old: oldItem, new: savingItem });

    expect(page.listItems()).toEqual([savingItem]);

    page.itemChanged({ old: savingItem, new: savedItem });

    expect(page.listItems()).toEqual([]);
  });

  it('switches to Active after reactivating completed items', () => {
    const page = Object.create(ListPageComponent.prototype) as {
      params: {
        listService: {
          setListItemsIsCompleted: () => Observable<void>;
        };
      };
      $list: WritableSignal<IListContext | undefined>;
      $space: WritableSignal<{ id: string }>;
      $listType: WritableSignal<undefined>;
      destroyed$: Subject<void>;
      doneFilter: WritableSignal<'all' | 'active' | 'completed' | undefined>;
      allListItems: WritableSignal<IListItemWithUiState[] | undefined>;
      listItems: WritableSignal<IListItemWithUiState[] | undefined>;
      isHideWatched: WritableSignal<boolean>;
      performing: WritableSignal<'reactivating completed' | undefined>;
      addingItems: IListItemWithUiState[];
      reactivateCompleted(): void;
    };
    page.params = {
      listService: { setListItemsIsCompleted: () => of(void 0) },
    };
    page.$list = signal({
      id: 'groceries',
      type: 'buy',
      brief: { type: 'buy', title: 'Groceries' },
    } as IListContext);
    page.$space = signal({ id: 'personal' });
    page.$listType = signal(undefined);
    page.destroyed$ = new Subject<void>();
    page.doneFilter = signal('completed');
    page.allListItems = signal([
      { brief: { id: 'milk', status: 'done' }, state: {} },
    ] as IListItemWithUiState[]);
    page.listItems = signal(undefined);
    page.isHideWatched = signal(false);
    page.performing = signal(undefined);
    page.addingItems = [];

    page.reactivateCompleted();

    expect(page.doneFilter()).toBe('active');
  });

  describe('deleteAll() / deleteCompleted()', () => {
    type DeletablePage = {
      allListItems: WritableSignal<IListItemWithUiState[] | undefined>;
      deleteItems(items?: IListItemWithUiState[]): void;
      deleteAll(): void;
      deleteCompleted(): void;
    };

    const items = [
      { brief: { id: 'a', status: 'active' }, state: {} },
      { brief: { id: 'b', status: 'done' }, state: {} },
    ] as IListItemWithUiState[];

    const setup = () => {
      const page = Object.create(
        ListPageComponent.prototype,
      ) as DeletablePage;
      page.allListItems = signal(items);
      const deleteItemsSpy = vi.fn();
      (page as unknown as { deleteItems: unknown }).deleteItems =
        deleteItemsSpy;
      return { page, deleteItemsSpy };
    };

    afterEach(() => {
      vi.restoreAllMocks();
    });

    it('deletes everything only after the user confirms', () => {
      const { page, deleteItemsSpy } = setup();
      const confirmSpy = vi
        .spyOn(globalThis, 'confirm')
        .mockReturnValueOnce(false);

      page.deleteAll();
      expect(confirmSpy).toHaveBeenCalledOnce();
      expect(deleteItemsSpy).not.toHaveBeenCalled();

      confirmSpy.mockReturnValueOnce(true);
      page.deleteAll();
      expect(deleteItemsSpy).toHaveBeenCalledExactlyOnceWith(items);
    });

    it('deletes only completed items, and only after the user confirms', () => {
      const { page, deleteItemsSpy } = setup();
      vi.spyOn(globalThis, 'confirm').mockReturnValue(true);

      page.deleteCompleted();

      expect(deleteItemsSpy).toHaveBeenCalledExactlyOnceWith([items[1]]);
    });

    it('skips the confirm and the delete when there is nothing to delete', () => {
      const page = Object.create(
        ListPageComponent.prototype,
      ) as DeletablePage;
      page.allListItems = signal([]);
      const deleteItemsSpy = vi.fn();
      (page as unknown as { deleteItems: unknown }).deleteItems =
        deleteItemsSpy;
      const confirmSpy = vi.spyOn(globalThis, 'confirm');
      vi.spyOn(globalThis, 'alert').mockImplementation(() => undefined);

      page.deleteAll();

      expect(confirmSpy).not.toHaveBeenCalled();
      expect(deleteItemsSpy).not.toHaveBeenCalled();
    });
  });

  it('navigates to the built-in Groceries list', () => {
    const navigateForwardToSpacePage = vi.fn().mockResolvedValue(true);
    const space = { id: 'family' } as ISpaceContext;
    const page = Object.create(ListPageComponent.prototype) as {
      space: ISpaceContext;
      spaceNav: {
        navigateForwardToSpacePage: typeof navigateForwardToSpacePage;
      };
      errorLogger: { logErrorHandler: () => (error: unknown) => void };
      goGroceries(): void;
    };
    // `space` and `spaceNav` are getter-only accessors on the SpaceBaseComponent
    // prototype (no setter), so a plain assignment would throw - shadow them
    // with own properties instead.
    Object.defineProperty(page, 'space', { value: space });
    Object.defineProperty(page, 'spaceNav', {
      value: { navigateForwardToSpacePage },
    });
    page.errorLogger = { logErrorHandler: () => () => undefined };

    page.goGroceries();

    expect(navigateForwardToSpacePage).toHaveBeenCalledExactlyOnceWith(
      space,
      'list/buy/groceries',
    );
  });
});
