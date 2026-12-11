import { signal, WritableSignal } from '@angular/core';
import { IListGroup, ListType } from '@sneat/extension-listus-contract';
import { Observable, of, Subject, throwError } from 'rxjs';
import { vi } from 'vitest';
import { ListsPageComponent } from './lists-page.component';

// The page is built from its prototype (as list-page.component.spec.ts
// does): its constructor needs the whole space/listus injector, while these
// tests are about the "New list" form's state and its create call.
type Page = {
  $listsLoaded: WritableSignal<boolean>;
  $listGroups: WritableSignal<IListGroup[] | undefined>;
  $newListType: WritableSignal<ListType>;
  $newListTitle: WritableSignal<string>;
  $creatingList: WritableSignal<boolean>;
  space?: { id: string; type: string };
  params: { listService: { createList: ReturnType<typeof vi.fn> } };
  errorLogger: {
    logError: ReturnType<typeof vi.fn>;
    logErrorHandler: ReturnType<typeof vi.fn>;
  };
  goList: ReturnType<typeof vi.fn>;
  submitNewList(event: Event): void;
  resetNewListForm(): void;
  destroyed$: Subject<void>;
  addTo(event: Event, listType?: ListType): void;
  newListNameInput: () => { setFocus: ReturnType<typeof vi.fn> } | undefined;
};

function newPage(
  createList: () => Observable<unknown> = () =>
    of({ id: 'AbC', type: 'do', brief: { type: 'do', title: 'Q1' } }),
): Page {
  const page = Object.create(ListsPageComponent.prototype) as Page;
  page.$listsLoaded = signal(false);
  page.$listGroups = signal<IListGroup[] | undefined>(undefined);
  page.$newListType = signal<ListType>('do');
  page.$newListTitle = signal('');
  page.$creatingList = signal(false);
  Object.defineProperty(page, 'space', {
    configurable: true,
    value: { id: 'acme', type: 'company' },
  });
  page.params = { listService: { createList: vi.fn(createList) } };
  page.errorLogger = {
    logError: vi.fn(),
    logErrorHandler: vi.fn(() => vi.fn()),
  };
  page.goList = vi.fn();
  page.destroyed$ = new Subject<void>();
  const nameInput = { setFocus: vi.fn(() => Promise.resolve()) };
  page.newListNameInput = () => nameInput;
  return page;
}

const submit = () => ({ preventDefault: vi.fn() }) as unknown as Event;

describe('ListsPageComponent "New list" form', () => {
  it('creates a list of the chosen type and opens it', () => {
    const page = newPage();
    page.$newListType.set('watch');
    page.$newListTitle.set('  Movies  ');
    page.submitNewList(submit());
    expect(page.params.listService.createList).toHaveBeenCalledWith({
      spaceID: 'acme',
      type: 'watch',
      title: 'Movies',
    });
    expect(page.goList).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'AbC', type: 'watch', title: 'Movies' }),
    );
    expect(page.$creatingList()).toBe(false);
    expect(page.$newListTitle()).toBe('');
  });

  it('does nothing for a blank name', () => {
    const page = newPage();
    page.$newListTitle.set('   ');
    page.submitNewList(submit());
    expect(page.params.listService.createList).not.toHaveBeenCalled();
  });

  it('reports a failed create and keeps what the user typed', () => {
    const page = newPage(() => throwError(() => new Error('boom')));
    page.$newListTitle.set('Q1');
    page.submitNewList(submit());
    expect(page.errorLogger.logError).toHaveBeenCalledWith(
      expect.any(Error),
      'Failed to create the list',
    );
    expect(page.goList).not.toHaveBeenCalled();
    expect(page.$creatingList()).toBe(false);
    expect(page.$newListTitle()).toBe('Q1');
  });

  it("a group's + picks that type in the form and focuses the name", () => {
    const page = newPage();
    const event = {
      preventDefault: vi.fn(),
      stopPropagation: vi.fn(),
    } as unknown as Event;
    page.addTo(event, 'buy');
    expect(page.$newListType()).toBe('buy');
    expect(page.newListNameInput()?.setFocus).toHaveBeenCalled();
    expect(page.params.listService.createList).not.toHaveBeenCalled();
  });

  describe('while create_list is in flight', () => {
    let response: Subject<unknown>;
    let page: Page;

    beforeEach(() => {
      response = new Subject();
      page = newPage(() => response);
      page.$newListTitle.set('Q1');
      page.submitNewList(submit());
    });

    it('disables a second submit', () => {
      expect(page.$creatingList()).toBe(true);
      page.submitNewList(submit());
      expect(page.params.listService.createList).toHaveBeenCalledOnce();
    });

    it('does not open the list once the page has left its space', () => {
      page.resetNewListForm();
      expect(page.$creatingList()).toBe(false);
      expect(page.$newListTitle()).toBe('');
      response.next({ id: 'AbC', type: 'do' });
      expect(page.goList).not.toHaveBeenCalled();
    });

    it('does not open the list once the page is destroyed', () => {
      page.destroyed$.next();
      response.next({ id: 'AbC', type: 'do' });
      expect(page.goList).not.toHaveBeenCalled();
    });
  });

  it('reports, and sends nothing, without a space', () => {
    const page = newPage();
    Object.defineProperty(page, 'space', { value: undefined });
    page.$newListTitle.set('Q1');
    page.submitNewList(submit());
    expect(page.params.listService.createList).not.toHaveBeenCalled();
    expect(page.errorLogger.logError).toHaveBeenCalledWith(
      'no space to create a list in',
    );
  });
});
