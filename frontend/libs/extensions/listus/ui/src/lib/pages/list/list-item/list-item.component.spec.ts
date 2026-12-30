import { ComponentFixture, TestBed } from '@angular/core/testing';
import { HttpErrorResponse } from '@angular/common/http';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { ToastController } from '@ionic/angular';
import { addIcons } from 'ionicons';
import * as ionicons from 'ionicons/icons';
import { RandomIdService } from '@sneat/random';
import { MediaService } from '@sneat/media';
import {
  IListItemSourceActionNavigator,
  LIST_ITEM_SOURCE_ACTION_NAVIGATOR,
} from '@sneat/extension-listus-contract';
import {
  ISourceLinkedDateTaskReader,
  SOURCE_LINKED_DATE_TASK_READER,
} from '@sneat/extension-calendarius-contract';
import { of, Subject, throwError } from 'rxjs';
import { ListusComponentBaseParams } from '../../../listus-component-base-params';
import type { ShoppingPrice } from '../../../shopping-price-actions';
import { ListDialogsService } from '../../dialogs/ListDialogs.service';
import { ListItemComponent } from './list-item.component';

// jsdom has no layout engine and cannot resolve the relative `svg/*.svg`
// URLs Ionicons lazily fetches for an unregistered icon name, so rendering
// any <ion-icon> used by this component's template throws `TypeError:
// Invalid URL`. Register the icons supplied by the host. The component
// registers the new action icons itself.
addIcons({
  'close-outline': ionicons.closeOutline,
  'trash-outline': ionicons.trashOutline,
  checkmark: ionicons.checkmark,
  trash: ionicons.trash,
});

describe('ListItemComponent linked task authority', () => {
  const errorLogger = { logError: vi.fn(), logErrorHandler: () => vi.fn() };
  const listService = {
    setListItemsIsCompleted: vi.fn(),
    saveListItemDateTask: vi.fn(),
    deleteListItems: vi.fn(),
    saveShoppingPrice: vi.fn(),
    shoppingPrices: {
      estimateShoppingLine: vi.fn(),
      formatShoppingMoney: vi.fn(),
      shoppingPriceInput: vi.fn(() => '2.25'),
      hasAmbiguousShoppingPriceComma: vi.fn(),
      parseShoppingPrice: vi.fn<(amount: string, currency: string) => ShoppingPrice | undefined>(
        () => ({ currency: 'EUR', regularUnitPriceMinor: 225 }),
      ),
    },
  };
  const sourceNavigator: IListItemSourceActionNavigator = {
    navigateToListItemSource: vi.fn(),
  };
  const dateTaskReader: ISourceLinkedDateTaskReader = {
    observeSourceLinkedDateTask: vi.fn(() =>
      of({
        happeningID: 'due-1',
        title: 'Pay electricity',
        dueDate: '2026-09-30',
        revision: 1,
        source: {
          namespace: 'listus',
          ownerSpaceID: 'space-1',
          recordID: 'do!tasks',
          lineID: 'item-1',
        },
        state: 'active' as const,
      }),
    ),
  };

  function createFixture(item: Record<string, unknown>, type = 'do', legacy = false) {
    TestBed.configureTestingModule({
      imports: [ListItemComponent],
      providers: [
        provideNoopAnimations(),
        {
          provide: ListusComponentBaseParams,
          useValue: {
            listService: legacy ? { ...listService, shoppingPrices: undefined, saveShoppingPrice: undefined } : listService,
            spaceParams: { errorLogger },
          },
        },
        { provide: ListDialogsService, useValue: {} },
        {
          provide: ToastController,
          useValue: { create: vi.fn().mockResolvedValue({ present: vi.fn() }) },
        },
        {
          provide: RandomIdService,
          useValue: { newRandomId: vi.fn().mockReturnValue('operation-1') },
        },
        { provide: MediaService, useValue: {} },
        {
          provide: LIST_ITEM_SOURCE_ACTION_NAVIGATOR,
          useValue: sourceNavigator,
        },
        { provide: SOURCE_LINKED_DATE_TASK_READER, useValue: dateTaskReader },
      ],
    });
    const fixture = TestBed.createComponent(ListItemComponent);
    fixture.componentRef.setInput('$doneFilter', 'active');
    fixture.componentRef.setInput('$listMode', 'swipe');
    fixture.componentRef.setInput('$listItemWithUiState', {
      brief: { id: 'item-1', title: type === 'buy' ? 'Milk' : 'Pay electricity', ...item },
      state: {},
    });
    fixture.componentRef.setInput('$list', {
      id: type === 'buy' ? 'groceries' : 'tasks',
      space: { id: 'space-1', type: 'family' },
      brief: { id: 'tasks', type, title: 'List' },
    });
    fixture.detectChanges();
    return fixture;
  }

  function create(item: Record<string, unknown>) {
    return createFixture(item).componentInstance as unknown as {
      setIsDone(value: boolean): void;
      onDueDateChanged(event: Event): void;
    };
  }

  function openPrice(fixture: ComponentFixture<ListItemComponent>): void {
    const root = fixture.nativeElement as HTMLElement;
    const toggle = root.querySelector<HTMLButtonElement>('.price-toggle');
    if (toggle) {
      toggle.click();
    } else {
      root.querySelector<HTMLButtonElement>('.item-action-icon')?.click();
      fixture.detectChanges();
      [...root.querySelectorAll<HTMLButtonElement>('.item-actions-menu button')]
        .find((button) => button.textContent.trim() === 'Set price')?.click();
    }
    fixture.detectChanges();
  }

  beforeEach(() => {
    vi.clearAllMocks();
    listService.setListItemsIsCompleted.mockReturnValue(of(undefined));
    listService.saveListItemDateTask.mockReturnValue(
      of({
        itemID: 'item-1',
        dateTask: {
          happening: {
            module: 'calendarius',
            collection: 'happenings',
            id: 'due-1',
          },
          source: { module: 'listus', collection: 'lists', id: 'do!tasks' },
          purpose: 'due-date',
          revision: 2,
        },
      }),
    );
    vi.mocked(sourceNavigator.navigateToListItemSource).mockResolvedValue(true);
  });

  it('edits the existing shopping item and retries the same price operation', () => {
    const fixture = createFixture({ createdAt: { seconds: 100, nanoseconds: 12_500_000 }, quantity: 2, unit: 'L' }, 'buy');
    const element = fixture.nativeElement as HTMLElement;
    openPrice(fixture);
    const form = element.querySelector<HTMLFormElement>('.price-editor');
    expect(form?.textContent).toContain('Regular price per L');
    listService.saveShoppingPrice.mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status: 503 })))
      .mockReturnValueOnce(of(void 0));
    const submit = () => form?.querySelector<HTMLButtonElement>('.price-save')?.click();
    submit();
    fixture.detectChanges();
    expect(element.querySelector('[role=alert]')?.textContent).toContain('try again');
    expect(document.activeElement).toBe(form?.querySelector('input'));
    submit();
    fixture.detectChanges();
    const [first, retry] = listService.saveShoppingPrice.mock.calls;
    expect(first?.[0]).toEqual({
      spaceID: 'space-1', listID: 'buy!groceries', requestID: expect.any(String),
      priceEdit: {
        itemID: 'item-1', expected: { createdAtMS: 100012, quantity: 2, unit: 'L' },
        price: { currency: 'EUR', regularUnitPriceMinor: 225 },
      },
    });
    expect(retry).toEqual(first);
    expect(element.querySelector('.price-editor')).toBeNull();
  });

  it('keeps pricing out of to-do lists', () => {
    const fixture = createFixture({});
    expect((fixture.nativeElement as HTMLElement).querySelector('.price-toggle')).toBeNull();
  });

  it.each([{ quantity: { value: 2, unit: 'L' } }, { quantity: 2, unit: 'L' }])(
    'renders shopping quantity in a legacy host without pricing support', (item) => {
      const fixture = createFixture(item, 'buy', true);
      const element = fixture.nativeElement as HTMLElement;
      expect(element.querySelector('.shopping-quantity')?.textContent).toContain('2 L');
      expect(element.querySelector('.price-toggle')).toBeNull();
    },
  );

  it.each(['0001-01-01T00:00:00Z', { seconds: -62_135_596_800, nanoseconds: 0 }])(
    'normalizes the legacy zero timestamp and offers an edit for an unavailable estimate', (createdAt) => {
      const fixture = createFixture({ createdAt, currency: 'EUR', regularUnitPriceMinor: 225 }, 'buy');
      const element = fixture.nativeElement as HTMLElement;
      const toggle = element.querySelector<HTMLButtonElement>('.price-toggle');
      expect(toggle?.getAttribute('aria-label')).toContain('Estimate unavailable · Edit price for Milk each');
      toggle?.click();
      fixture.detectChanges();
      listService.saveShoppingPrice.mockReturnValueOnce(of(void 0));
      element.querySelector<HTMLButtonElement>('.price-save')?.click();
      expect(listService.saveShoppingPrice).toHaveBeenLastCalledWith(expect.objectContaining({
        priceEdit: expect.objectContaining({ expected: expect.objectContaining({ createdAtMS: 0 }) }),
      }));
    },
  );

  it('discards an old failed save when the row is reused in a new list', () => {
    const fixture = createFixture({}, 'buy');
    const element = fixture.nativeElement as HTMLElement;
    const pending = new Subject<void>();
    listService.saveShoppingPrice.mockReturnValueOnce(pending).mockReturnValueOnce(of(void 0));
    const open = () => openPrice(fixture);
    const save = () => element.querySelector<HTMLButtonElement>('.price-save')?.click();
    open();
    fixture.detectChanges();
    save();
    fixture.componentRef.setInput('$list', { id: 'to-buy', space: { id: 'space-2' }, brief: { type: 'buy' } });
    fixture.detectChanges();
    expect(element.querySelector<HTMLButtonElement>('.item-action-icon')?.disabled).toBe(true);
    pending.error(new HttpErrorResponse({ status: 503 }));
    fixture.detectChanges();
    open();
    fixture.detectChanges();
    expect(element.querySelector('[role=alert]')).toBeNull();
    save();
    const [oldRequest, newRequest] = listService.saveShoppingPrice.mock.calls.map(([request]) => request);
    expect(newRequest).toMatchObject({ spaceID: 'space-2', listID: 'buy!to-buy' });
    expect(oldRequest.requestID).not.toEqual(newRequest.requestID);
  });

  it.each([[401, 'permission'], [403, 'permission'], [409, 'check the item'], [413, 'list is full']])(
    'gives a specific reason and blocks direct retry for HTTP %s', (status, message) => {
      const fixture = createFixture({}, 'buy');
      const element = fixture.nativeElement as HTMLElement;
      openPrice(fixture);
      listService.saveShoppingPrice.mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status })));
      element.querySelector<HTMLButtonElement>('.price-save')?.click();
      fixture.detectChanges();
      expect(element.querySelector('[role=alert]')?.textContent).toContain(message);
      expect(element.querySelector<HTMLButtonElement>('.price-save')?.disabled).toBe(true);
      expect(document.activeElement).toBe(element.querySelector('.price-editor .row-editor-close:not(.price-remove)'));
    },
  );

  it('explains an ambiguous comma without sending a price request', () => {
    const fixture = createFixture({ currency: 'IQD', regularUnitPriceMinor: 12345 }, 'buy');
    const element = fixture.nativeElement as HTMLElement;
    openPrice(fixture);
    const input = element.querySelector<HTMLInputElement>('.price-editor input[inputmode=decimal]');
    if (!input) {
      throw new Error('Price input is missing');
    }
    input.value = '25,000';
    input.dispatchEvent(new Event('input'));
    listService.shoppingPrices.parseShoppingPrice.mockReturnValueOnce(undefined);
    listService.shoppingPrices.hasAmbiguousShoppingPriceComma.mockReturnValueOnce(true);
    element.querySelector<HTMLButtonElement>('.price-save')?.click();
    fixture.detectChanges();
    expect(element.querySelector('[role=alert]')?.textContent).toContain('25.000. Enter thousands without separators, such as 25000');
    expect(document.activeElement).toBe(input);
    expect(listService.saveShoppingPrice).not.toHaveBeenCalled();
  });

  it('toggles the inline price editor and resumes the same draft from item actions', () => {
    const fixture = createFixture({ currency: 'EUR', regularUnitPriceMinor: 225 }, 'buy');
    const element = fixture.nativeElement as HTMLElement;
    const toggle = element.querySelector<HTMLButtonElement>('.price-toggle');
    openPrice(fixture);
    const input = element.querySelector<HTMLInputElement>('input[inputmode=decimal]');
    expect(document.activeElement).toBe(input);
    expect(toggle?.getAttribute('aria-expanded')).toBe('true');
    if (!input) {
      throw new Error('Price input is missing');
    }
    input.value = '3.50';
    input.dispatchEvent(new Event('input'));
    const actions = element.querySelector<HTMLButtonElement>('.item-action-icon');
    actions?.click();
    fixture.detectChanges();
    expect(element.querySelector('.price-editor')).toBeNull();
    expect(toggle?.getAttribute('aria-expanded')).toBe('false');
    expect(actions?.getAttribute('aria-expanded')).toBe('true');
    [...element.querySelectorAll<HTMLButtonElement>('.item-actions-menu button')]
      .find((button) => button.textContent.trim() === 'Edit price')?.click();
    fixture.detectChanges();
    expect(element.querySelectorAll('.price-editor')).toHaveLength(1);
    expect(actions?.getAttribute('aria-expanded')).toBe('false');
    const restoredInput = element.querySelector<HTMLInputElement>('input[inputmode=decimal]');
    expect(restoredInput?.value).toBe('3.50');
    expect(document.activeElement).toBe(restoredInput);
    toggle?.click();
    fixture.detectChanges();
    expect(element.querySelector('.price-editor')).toBeNull();
    expect(toggle?.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(toggle);
  });

  it('returns focus to Actions after removing a price even when the item snapshot is late', () => {
    const fixture = createFixture({ currency: 'EUR', regularUnitPriceMinor: 225 }, 'buy');
    const element = fixture.nativeElement as HTMLElement;
    const save = new Subject<void>();
    listService.saveShoppingPrice.mockReturnValueOnce(save);
    openPrice(fixture);
    element.querySelector<HTMLElement>('.price-editor .price-remove')?.click();
    fixture.detectChanges();
    expect(listService.saveShoppingPrice).toHaveBeenCalledWith(expect.objectContaining({
      priceEdit: expect.objectContaining({ price: {} }),
    }));
    save.next();
    save.complete();
    fixture.detectChanges();
    const actions = element.querySelector('.item-action-icon');
    expect(element.querySelector('.price-toggle')).not.toBeNull();
    expect(document.activeElement).toBe(actions);
    fixture.componentRef.setInput('$listItemWithUiState', { brief: { id: 'item-1', title: 'Milk' }, state: {} });
    fixture.detectChanges();
    expect(element.querySelector('.price-toggle')).toBeNull();
    expect(document.activeElement).toBe(actions);
  });

  it.each([
    ['superseded', 'see the item’s current price'],
    ['item-removed', 'item has since been removed'],
  ])('explains a %s replay and offers Close without issuing a new save', (outcome, message) => {
    const fixture = createFixture({}, 'buy');
    const element = fixture.nativeElement as HTMLElement;
    openPrice(fixture);
    listService.saveShoppingPrice.mockReturnValueOnce(throwError(() => new HttpErrorResponse({ status: 503 })))
      .mockReturnValueOnce(of(outcome));
    const submit = element.querySelector<HTMLButtonElement>('.price-save');
    submit?.click();
    fixture.detectChanges();
    submit?.click();
    fixture.detectChanges();
    const calls = listService.saveShoppingPrice.mock.calls;
    expect(calls).toHaveLength(2);
    expect(calls[0]).toEqual(calls[1]);
    expect(element.querySelector('[role=alert]')?.textContent).toContain(message);
    const close = element.querySelector<HTMLButtonElement>('.price-editor .row-editor-close:not(.price-remove)');
    expect(close?.textContent?.trim()).toBe('Close');
    expect(document.activeElement).toBe(close);
    expect(submit?.disabled).toBe(true);
    close?.click();
    fixture.detectChanges();
    expect(element.querySelector('.price-editor')).toBeNull();
    expect(document.activeElement).toBe(element.querySelector('.item-action-icon'));
    expect(listService.saveShoppingPrice).toHaveBeenCalledTimes(2);
  });

  it('opens the compact task photo control and focuses the photo group', () => {
    const fixture = createFixture({});
    const element = fixture.nativeElement as HTMLElement;
    const toggle = element.querySelector<HTMLButtonElement>('.photo-editor-toggle');
    expect(toggle?.querySelector('ion-icon')?.getAttribute('name')).toBe('camera-outline');
    expect(toggle?.getAttribute('aria-expanded')).toBe('false');
    toggle?.click();
    fixture.detectChanges();
    const group = element.querySelector('.row-photo-editor');
    expect(group?.getAttribute('aria-label')).toBe('Photo for Pay electricity');
    expect(toggle?.getAttribute('aria-expanded')).toBe('true');
    expect(document.activeElement).toBe(group);
    group?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    expect(element.querySelector('.row-photo-editor')).toBeNull();
    expect(toggle?.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(toggle);
  });

  it('only mounts the media editor on request and restores focus on close', () => {
    const fixture = createFixture({}, 'buy');
    const element = fixture.nativeElement as HTMLElement;
    const toggle = element.querySelector<HTMLButtonElement>('.item-action-icon');
    expect(toggle?.getAttribute('aria-label')).toBe('Actions for Milk');
    expect(toggle?.querySelector('ion-icon')?.getAttribute('name')).toBe('ellipsis-horizontal');
    expect(element.querySelector('.price-toggle')).toBeNull();
    expect(element.querySelector('sneat-media-editor')).toBeNull();
    toggle?.click();
    fixture.detectChanges();
    const menu = element.querySelector('.item-actions-menu');
    expect(document.activeElement).toBe(menu);
    expect(menu?.querySelector('sneat-media-editor')?.textContent).toContain('Add image');
    expect(element.querySelector('.row-photo-editor')).toBeNull();
    expect(menu?.querySelector('input[type=file]')?.closest('ion-reorder')).toBeNull();
    menu?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    expect(element.querySelector('sneat-media-editor')).toBeNull();
    expect(document.activeElement).toBe(toggle);
  });

  it('labels row removal explicitly and keeps its confirmation and return focus', () => {
    const fixture = createFixture({}, 'buy');
    const element = fixture.nativeElement as HTMLElement;
    const toggle = element.querySelector<HTMLButtonElement>('.item-action-icon');
    expect(element.querySelector('.item-action-remove')).toBeNull();
    toggle?.click();
    fixture.detectChanges();

    const remove = element.querySelector<HTMLButtonElement>('.item-action-remove');
    expect(remove?.textContent?.trim()).toBe('Remove item');
    expect(remove?.getAttribute('aria-label')).toBe('Remove item Milk');
    const confirmation = vi.spyOn(window, 'confirm').mockReturnValue(false);
    try {
      remove?.click();
      fixture.detectChanges();
      expect(confirmation).toHaveBeenCalledExactlyOnceWith('Remove "Milk" from this list?');
      expect(listService.deleteListItems).not.toHaveBeenCalled();
      expect(document.activeElement).toBe(toggle);
    } finally {
      confirmation.mockRestore();
    }
  });

  it('mounts a reorder handle only in reorder mode', () => {
    const fixture = createFixture({}, 'buy');
    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('ion-reorder')).toBeNull();
    fixture.componentRef.setInput('$listMode', 'reorder');
    fixture.detectChanges();
    expect(element.querySelector('ion-reorder')?.getAttribute('aria-label')).toBe('Reorder Milk');
    expect(element.querySelector('.item-action-icon')?.closest('ion-reorder')).toBeNull();
  });

  it('delegates source-managed completion to the owning extension', async () => {
    const component = create({
      sourceManagement: {
        source: {
          module: 'debtus',
          collection: 'sourceObligations',
          id: 'bill-1',
        },
        purpose: 'payment-due',
        completion: {
          disposition: 'requires_input',
          actionID: 'record-payment',
        },
      },
    });

    component.setIsDone(true);
    await Promise.resolve();

    expect(sourceNavigator.navigateToListItemSource).toHaveBeenCalledOnce();
    expect(listService.setListItemsIsCompleted).not.toHaveBeenCalled();
    expect(listService.saveListItemDateTask).not.toHaveBeenCalled();
  });

  it('uses the Calendar-coordinated endpoint and keeps the retry operation ID', () => {
    const component = create({
      dateTask: {
        happening: {
          module: 'calendarius',
          collection: 'happenings',
          id: 'due-1',
        },
        source: { module: 'listus', collection: 'lists', id: 'do!tasks' },
        purpose: 'due-date',
        revision: 1,
      },
    });
    listService.saveListItemDateTask.mockReturnValueOnce(
      throwError(() => new Error('network')),
    );

    component.setIsDone(true);
    component.setIsDone(true);

    const [first, second] = listService.saveListItemDateTask.mock.calls;
    expect(first[0].operationID).toBe('operation-1');
    expect(second[0]).toEqual(first[0]);
    expect(listService.setListItemsIsCompleted).not.toHaveBeenCalled();
  });

  it('adds a due date through the Calendar-coordinated endpoint', () => {
    const component = create({});
    const input = document.createElement('input');
    input.value = '2026-09-30';

    component.onDueDateChanged({
      target: input,
      preventDefault: vi.fn(),
      stopPropagation: vi.fn(),
    } as unknown as Event);

    expect(listService.saveListItemDateTask).toHaveBeenCalledWith({
      spaceID: 'space-1',
      listID: 'do!tasks',
      itemID: 'item-1',
      operationID: 'operation-1',
      expectedTaskRevision: 0,
      dueDate: '2026-09-30',
      state: 'active',
    });
    expect(listService.setListItemsIsCompleted).not.toHaveBeenCalled();
  });

  it('keeps the Listus photo as a shared-media forward reference after linking', () => {
    const component = create({});
    const changed = vi.fn();
    (
      component as unknown as {
        itemChanged: { subscribe(listener: (value: unknown) => void): void };
        onPhotoChanged(mediaID: string | undefined): void;
      }
    ).itemChanged.subscribe(changed);

    (
      component as unknown as { onPhotoChanged(mediaID: string): void }
    ).onPhotoChanged('media-oatmeal');

    expect(changed).toHaveBeenCalledWith({
      old: { brief: { id: 'item-1', title: 'Pay electricity' }, state: {} },
      new: {
        brief: {
          id: 'item-1',
          title: 'Pay electricity',
          photo: { mediaID: 'media-oatmeal' },
        },
        state: {},
      },
    });
  });

  it('opens a photo from thumbnail to preview and then large presentation', () => {
    const component = create({}) as unknown as {
      $photoPresentation(): 'thumbnail' | 'preview' | 'large';
      togglePhotoPreview(event: Event): void;
    };
    const event = {
      preventDefault: vi.fn(),
      stopPropagation: vi.fn(),
    } as unknown as Event;

    component.togglePhotoPreview(event);
    expect(component.$photoPresentation()).toBe('preview');

    component.togglePhotoPreview(event);
    expect(component.$photoPresentation()).toBe('large');

    component.togglePhotoPreview(event);
    expect(component.$photoPresentation()).toBe('thumbnail');
  });

  it('reopens with the Calendar-owned due date loaded after a cold read', () => {
    const component = create({
      status: 'done',
      dateTask: {
        happening: {
          module: 'calendarius',
          collection: 'happenings',
          itemID: 'due-1',
        },
        source: { module: 'listus', collection: 'lists', itemID: 'do!tasks' },
        purpose: 'due-date',
        revision: 1,
      },
    });

    component.setIsDone(false);

    expect(listService.saveListItemDateTask).toHaveBeenCalledWith(
      expect.objectContaining({
        expectedTaskRevision: 1,
        dueDate: '2026-09-30',
        state: 'active',
      }),
    );
    expect(listService.setListItemsIsCompleted).not.toHaveBeenCalled();
  });
});
