import { NgOptimizedImage } from '@angular/common';
import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  computed,
  effect,
  afterNextRender,
  Injector,
  signal,
  viewChild,
  inject,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute } from '@angular/router';
import {
  IonBackButton,
  IonButton,
  IonButtons,
  IonCard,
  IonCardContent,
  IonCol,
  IonContent,
  IonFooter,
  IonGrid,
  IonHeader,
  IonIcon,
  IonItem,
  IonLabel,
  IonList,
  IonReorder,
  IonReorderGroup,
  IonRow,
  IonSegment,
  IonSegmentButton,
  IonSelect,
  IonSelectOption,
  IonSpinner,
  IonText,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import { ContactusServicesModule } from '@sneat/extension-contactus';
import { SharedWithComponent } from '@sneat/extension-contactus-ui';
import { RandomIdService } from '@sneat/random';
import { SpaceServiceModule } from '@sneat/space-services';
import { listAddRemoveAnimation } from '@sneat/core';
import { ClassName } from '@sneat/ui';
import { ListusCoreServicesModule } from '../../services';
import { ConnectionStatusChipComponent } from '../../connection-status-chip.component';
import { SpaceComponentBaseParams } from '@sneat/space-components';
import {
  IListContext,
  IListItemBrief,
  IDeleteListItemsRequest,
  IReorderListItemsRequest,
  ISetListItemsIsComplete,
} from '@sneat/extension-listus-contract';
import { CurrencyTotal } from '../../shopping-price-actions';
import { takeUntil } from 'rxjs';
import { ListusComponentBaseParams } from '../../listus-component-base-params';
import { IListusAppStateService } from '../../services';
import { BaseListPage } from '../base-list-page';
import { ListDialogsService } from '../dialogs/ListDialogs.service';
import { IListItemWithUiState } from './list-item-with-ui-state';
import { ListItemComponent } from './list-item/list-item.component';
import { NewListItemComponent } from './new-list-item/new-list-item.component';
import { WatchMovieCardComponent } from './watch-movie-card/watch-movie-card.component';

type ListPageSegment = 'list' | 'cards' | 'recipes' | 'settings' | 'discover';
type ListPagePerforming =
  | 'reactivating completed'
  | 'deleting completed'
  | 'clear list';

import { listEmoji } from '../lists/built-in-lists';
@Component({
  selector: 'listus-list',
  templateUrl: './list-page.component.html',
  imports: [
    ListusCoreServicesModule,
    NgOptimizedImage,
    ContactusServicesModule,
    ListItemComponent,
    NewListItemComponent,
    WatchMovieCardComponent,
    SpaceServiceModule,
    SharedWithComponent,
    IonHeader,
    IonToolbar,
    IonButtons,
    IonBackButton,
    IonTitle,
    IonButton,
    IonIcon,
    IonContent,
    IonCard,
    IonSegment,
    IonSegmentButton,
    FormsModule,
    IonItem,
    IonLabel,
    IonSelect,
    IonSelectOption,
    IonList,
    IonReorderGroup,
    IonCardContent,
    IonText,
    IonCol,
    IonRow,
    IonGrid,
    IonReorder,
    IonSpinner,
    IonFooter,
    ConnectionStatusChipComponent,
  ],
  animations: listAddRemoveAnimation,
  styleUrls: ['./list-page.component.scss'],
  providers: [
    { provide: ClassName, useValue: 'ListPageComponent' },
    SpaceComponentBaseParams,
    ListusComponentBaseParams,
    // Not injected by this component itself - provided here so the child
    // ListItemComponent's per-item "copy to list" dialog resolves it via DI.
    ListDialogsService,
    RandomIdService,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ListPageComponent extends BaseListPage {
  private readonly listusAppStateService = inject(IListusAppStateService);
  private readonly changeDetectorRef = inject(ChangeDetectorRef);
  private readonly injector = inject(Injector);
  private readonly focusItemID = inject(ActivatedRoute).snapshot.queryParamMap.get('itemID');

  protected readonly listEmoji = listEmoji;
  protected readonly formatShoppingMoney = (total: CurrencyTotal): string =>
    this.listService.shoppingPrices?.formatShoppingMoney(total) ?? '';
  protected readonly shoppingEstimate = computed(() => {
    const list = this.$list();
    if (!list?.dbo || list.type !== 'buy') {
      return undefined;
    }
    return this.listService.shoppingPrices?.estimateShoppingList({
      spaceID: list.space.id,
      listID: list.id.includes('!') ? list.id : `buy!${list.id}`,
    }, list.dbo);
  });
  protected readonly isPersisting = signal(false);
  protected readonly isHideWatched = signal(false);
  protected readonly isReordering = signal(false);
  protected readonly isChangingDoneFilter = signal(false);

  protected readonly listMode = signal<'reorder' | 'swipe'>('swipe');
  protected readonly doneFilter = signal<
    'all' | 'active' | 'completed' | undefined
  >(undefined);
  protected readonly segment = signal<ListPageSegment>('list');
  protected readonly allListItems = signal<
    IListItemWithUiState[] | undefined
  >(undefined);
  protected readonly listItems = signal<IListItemWithUiState[] | undefined>(
    undefined,
  );
  protected readonly newListItem =
    viewChild<NewListItemComponent>('newListItem');
  protected addingItems: IListItemWithUiState[] = [];
  protected readonly performing = signal<ListPagePerforming | undefined>(
    undefined,
  );
  protected readonly isDeletingList = signal(false);

  // protected completedListItems?: IListItemWithUiState[];
  // protected activeListItems?: IListItemWithUiState[];

  constructor() {
    const params = inject(ListusComponentBaseParams);

    super(params);
    const listusAppStateService = this.listusAppStateService;
    this.preloader.markAsPreloaded('list');

    // Wire up the "add new item" component reactively rather than once in
    // ngAfterViewInit: it is rendered conditionally (watch/recipes lists and the
    // "settings" segment omit it), so the view child appears and disappears as
    // the user navigates. An effect re-subscribes whenever it (re)appears and
    // tears the old subscriptions down on change/destroy. Absence is a valid
    // state — no error is logged for it.
    effect((onCleanup) => {
      const newListItem = this.newListItem();
      if (!newListItem) {
        return;
      }
      const subscriptions = [
        newListItem.adding.subscribe((item: IListItemWithUiState) => {
          this.addingItems.push(item);
          this.applyFilter();
        }),
        newListItem.added.subscribe((item: IListItemWithUiState) => {
          this.addingItems = this.addingItems.map((current) =>
            current.brief.id === item.brief.id ? item : current,
          );
          this.applyFilter();
        }),
        newListItem.failedToAdd.subscribe((id: string): void => {
          this.addingItems = this.addingItems.filter((v) => v.brief.id !== id);
        }),
      ];
      onCleanup(() => subscriptions.forEach((sub) => sub.unsubscribe()));
    });

    if (location.pathname.includes('/lists')) {
      // TODO: document why & how it is possible
      return;
    }
    listusAppStateService.changed.subscribe((appState) => {
      this.isHideWatched.set(!appState.showWatched);
      // Re-filter so the persisted "Hide watched" toggle actually hides/shows
      // watched movies (it used to be a visible control that did nothing).
      this.applyFilter();
    });
  }

  public setEditMode(e: Event, v: 'reorder' | 'swipe'): boolean {
    e.preventDefault();
    e.stopPropagation();
    this.listMode.set(v);
    return false;
  }

  public clickShowWatchedMovies(): void {
    this.listusAppStateService.setShowWatched(this.isHideWatched());
  }

  // ngOnInit(): void {
  // 	super.ngOnInit();
  // 	const { pathname } = location;
  // 	if (pathname.includes('/lists')) {
  // 		return;
  // 	}
  // 	if (pathname.includes('/recipes')) {
  // 		this.segment = 'cards';
  // 		this.listType = 'recipe';
  // 	} else if (pathname.includes('/watch')) {
  // 		this.segment = 'cards';
  // 		this.listType = 'watch';
  // 	}
  // 	this.preloader.preload(['lists']);
  // }

  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  public onIsDoneFilterChanged(_event: Event): void {
    // Tab changes replace a whole result set. Keep them immediate so the
    // completion-only fade-and-collapse animation is not replayed for every
    // row filtered out by the new tab.
    this.isChangingDoneFilter.set(true);
    this.applyFilter();
    afterNextRender(
      () => this.isChangingDoneFilter.set(false),
      { injector: this.injector },
    );
  }

  protected override setList(list: IListContext): void {
    if (this.isReordering()) {
      return;
    }
    super.setList(list);
    // Watch-typed lists render as movie cards, not the generic checklist -
    // route to the "cards" segment as soon as the list type is known (the
    // segment control itself is not wired up to any UI toggle yet).
    if (list.brief?.type === 'watch' && this.segment() !== 'cards') {
      this.segment.set('cards');
    }
    let allListItems: IListItemWithUiState[] | undefined =
      list.dbo === undefined
        ? undefined
        : list.dbo?.items
          ? list.dbo.items.map((item) => {
              return { brief: item, state: {} };
            })
          : [];
    if (allListItems && this.addingItems.length) {
      const persistedIDs = new Set(
        (list.dbo?.items || []).map((item) => item.id),
      );
      this.addingItems = this.addingItems.filter(
        (item) => !persistedIDs.has(item.brief.id),
      );
      if (this.addingItems.length) {
        allListItems = [...allListItems, ...this.addingItems];
      }
    }
    this.allListItems.set(allListItems);
    this.applyFilter();
  }

  // protected isWatched(movie: IMovie, userId: string): boolean {
  // 	console.log(movie, 'userId', userId);
  // 	console.warn('isWatched is not implemented yet');
  // 	return false;
  // 	//return this.listusDbService.isWatched(movie, userId);
  // }

  protected removeIsWatchedFromWatchlist(): void {
    const watchedItems = this.allListItems()?.filter(
      (li) => li.brief.status === 'done',
    );
    if (!watchedItems?.length) {
      alert('You have no watched movies');
      return;
    }
    // Irreversible bulk delete - a short single-button confirm is enough here
    // (see sneat-specs/standards/frontend-ux/modals.md "Destructive confirmation").
    if (!confirm('Delete watched movies?')) {
      return;
    }
    this.deleteItems(watchedItems);
  }

  protected itemChanged(changedItem: {
    old: IListItemWithUiState;
    new: IListItemWithUiState;
  }): void {
    const allListItems = this.allListItems();
    if (allListItems) {
      const itemIndex = allListItems.findIndex(
        (item) => item === changedItem.old,
      );
      if (itemIndex >= 0) {
        const updated = [...allListItems];
        updated[itemIndex] = changedItem.new;
        this.allListItems.set(updated);
        if (changedItem.new.state.isChangingIsDone) {
          // Keep an item visible (but disabled) while its completion change is
          // being saved. Filtering it now would remove it before Angular can
          // run the shared fade-and-collapse leave animation on success.
          this.listItems.update((items) =>
            items?.map((item) =>
              item === changedItem.old ? changedItem.new : item,
            ),
          );
          return;
        }
        this.applyFilter();
      }
    }
  }

  protected goListItem(item: IListItemBrief): void {
    if (!this.space) {
      return;
    }
    if (item.subListId) {
      const path = item.subListType === 'recipes' ? 'recipe' : 'list';
      this.spaceNav
        .navigateForwardToSpacePage(this.space, path, {
          state: { list: this.list, listItem: item },
        })
        .catch(this.errorLogger.logError);
    }
  }

  protected deleteList(): void {
    const list = this.list;
    if (!list?.id || !list.brief || !this.space || this.isDeletingList()) {
      return;
    }
    if (!confirm(`Delete “${list.brief.title}” and all its items?`)) {
      return;
    }
    this.isDeletingList.set(true);
    this.listService
      .deleteList(this.space, list.id)
      .pipe(takeUntil(this.destroyed$))
      .subscribe({
        next: () => {
          this.spaceNav
            .navigateBackToSpacePage(this.space, 'lists', { replaceUrl: true })
            .catch(
              this.errorLogger.logErrorHandler('Failed to leave deleted list'),
            );
        },
        error: (err) => {
          this.isDeletingList.set(false);
          this.errorLogger.logError(err, 'Failed to delete list');
        },
      });
  }

  protected reorder(e: Event): void {
    const event = e as CustomEvent<{
      from: number;
      to: number;
      complete: (
        list: boolean | IListItemWithUiState[],
      ) => IListItemWithUiState[];
    }>;
    const allListItems = this.allListItems();
    if (allListItems) {
      // temp mock
      let movingItem = allListItems[event.detail.from];
      movingItem = {
        ...movingItem,
        state: { ...movingItem.state, isReordering: true },
      };
      const updated = [...allListItems];
      updated[event.detail.from] = movingItem;
      this.allListItems.set(updated);
      event.detail.complete(updated);
      this.applyFilter();
      if (!this.space || !this.list?.brief) {
        return;
      }
      const request: IReorderListItemsRequest = {
        spaceID: this.space.id,
        listID: this.list.id,
        // listType: this.list.brief?.type,
        itemIDs: [movingItem.brief.id],
        toIndex: event.detail.to,
      };
      this.listService.reorderListItems(request).subscribe({
        complete: () => {
          movingItem = {
            ...movingItem,
            state: { ...movingItem.state, isReordering: true },
          };
          const current = this.allListItems();
          if (current) {
            const next = [...current];
            next[event.detail.from] = movingItem;
            this.allListItems.set(next);
          }
          this.isReordering.set(false);
        },
        error: this.errorLogger.logErrorHandler('failed to reorder list items'),
      });
      setTimeout(() => {
        if (!this.allListItems()) {
          return;
        }
      }, 1000);
    }
    console.log(
      `ListPage.reorder(from=${event.detail.from}, to=${event.detail.to})`,
    );

    // this.listService.reorderListItems(
    // 	this.createListItemCommandParams(undefined),
    // 	listDto => {
    // 		console.log('ListPage.reorder() => event.detail.complete()');
    // 		if (!listDto.items) {
    // 			throw new Error('!listDto.items');
    // 		}
    // 		event.detail.complete(listDto.items);
    // 	},
    // )
    // 	.subscribe({
    // 		next: listDto => {
    // 			this.listDto = listDto;
    // 			this.listInfo = createListInfoFromDto(listDto, this.shortListId);
    // 			if (!listDto.items) {
    // 				throw new Error('!listDto.items');
    // 			}
    // 			this.listItems = listDto.items;
    // 			console.log('ListPage.reorder() => completed');
    // 		},
    // 		error: err => {
    // 			event.detail.complete(false);
    // 			this.errorLogger.logError(err);
    // 		},
    // 	});
  }

  protected newItem(): void {
    if (!this.list) {
      throw new Error('!this.listItems');
    }
    switch (this.list?.brief?.type) {
      // These types all render the inline `listus-new-list-item` add field
      // (see the template's `$listType() !== "watch" && $listType() !== "recipes"`
      // guard), so the header "+" button should just focus it, same as `default`.
      // Previously each was a bare `break`, silently no-opping the "+" button
      // (e.g. on the built-in Groceries "buy" list) instead of focusing the add
      // input - the user still could type directly into the always-visible
      // input, but the toolbar button did nothing.
      case 'buy':
      case 'cook':
      case 'do':
      case 'other':
      case 'rsvp':
        this.focusAddInput();
        break;
      case 'recipes':
        // Recipes lists don't render the inline add field - adding a recipe
        // needs its own flow, not yet implemented.
        break;
      case 'watch': {
        if (!this.space || !this.list?.id) {
          this.errorLogger.logError('no space or list context');
          break;
        }
        this.spaceNav
          .navigateForwardToSpacePage(
            this.space,
            `list/${this.list.type}/${this.listID}/add`,
            { state: { list: this.list } },
          )
          .catch(
            this.errorLogger.logErrorHandler(
              'Failed to navigate to add-to-watch page',
            ),
          );
        break;
      }
      default:
        this.focusAddInput();
        break;
    }
  }

  protected focusAddInput(): void {
    this.newListItem()?.focus();
  }

  // Navigates to the Discover page for this list (route
  // `list/:listType/:listID/discover` - shipped by the consuming app, e.g.
  // sneat-apps' movies Discover page over `listus/movies/identify`). Entry
  // points: the watch-list footer "Discover" button and the (previously dead)
  // "Got it, show recommendations" button of the discover segment.
  protected goDiscover(): void {
    if (!this.space || !this.list?.id) {
      this.errorLogger.logError('no space or list context');
      return;
    }
    this.spaceNav
      .navigateForwardToSpacePage(
        this.space,
        `list/${this.list.type}/${this.listID}/discover`,
        { state: { list: this.list } },
      )
      .catch(
        this.errorLogger.logErrorHandler(
          'Failed to navigate to discover page',
        ),
      );
  }

  protected deleteCompleted(): void {
    const items = this.allListItems()?.filter(
      (li) => li.brief.status === 'done',
    );
    if (!items?.length) {
      alert('You have no completed items');
      return;
    }
    // Irreversible bulk delete - a short single-button confirm is enough here
    // (see sneat-specs/standards/frontend-ux/modals.md "Destructive confirmation").
    if (!confirm(`Delete ${items.length} completed item(s)?`)) {
      return;
    }
    this.deleteItems(items);
  }

  protected deleteAll(): void {
    const items = this.allListItems();
    if (!items?.length) {
      alert('Nothing to delete');
      return;
    }
    // Irreversible bulk delete - a short single-button confirm is enough here
    // (see sneat-specs/standards/frontend-ux/modals.md "Destructive confirmation").
    if (!confirm(`Delete all ${items.length} item(s)?`)) {
      return;
    }
    this.deleteItems(items);
  }

  private deleteItems(items?: IListItemWithUiState[]): void {
    if (!this.space || !this.list?.brief || !items) {
      return;
    }
    let deletingItems: IListItemWithUiState[] = [];
    items.forEach((li) => {
      li = { ...li, state: { ...li.state, isDeleting: true } };
      deletingItems.push(li);
    });
    if (!items.length) {
      alert('Nothing to delete');
      return;
    }
    const request: IDeleteListItemsRequest = {
      spaceID: this.space.id,
      listID: this.list.id,
      // listType: this.list.brief.type,
      itemIDs: deletingItems.map((li) => li.brief.id),
    };
    this.changeDetectorRef.markForCheck();
    this.listService.deleteListItems(request).subscribe({
      error: this.errorLogger.logErrorHandler('failed to delete list items'),
      complete: () => {
        deletingItems = deletingItems.map((li) =>
          Object.assign(li, { state: { ...li.state, isDeleting: false } }),
        );
      },
    });
  }

  protected reactivateCompleted(): void {
    const allListItems = this.allListItems();
    if (!this.list?.brief || !this.space || !allListItems) {
      return;
    }
    const request: ISetListItemsIsComplete = {
      spaceID: this.space.id,
      listID: this.list.id,
      // listType: this.list.brief.type,
      isDone: false,
      itemIDs: allListItems
        .filter((li) => li.brief.status === 'done')
        .map((li) => li.brief.id),
    };
    if (!request.itemIDs.length) {
      alert('You have no completed items');
      return;
    }
    this.performing.set('reactivating completed');
    this.listService
      .setListItemsIsCompleted(request)
      .pipe(takeUntil(this.destroyed$))
      .subscribe({
        next: () => {
          this.doneFilter.set('active');
          this.applyFilter();
          this.performing.set(undefined);
        },
        error: (err) => {
          this.performing.set(undefined);
          this.errorLogger.logError(
            err,
            'failed to reactivate all completed items',
          );
        },
      });
  }

  // Navigates to the built-in "Groceries" buy-list (see built-in-lists.ts:
  // type 'buy', id 'groceries' - the same target `ListDialogsService`
  // defaults recipe items to). Only ever shown from a recipe list's footer.
  protected goGroceries(): void {
    if (!this.space?.id) {
      this.errorLogger.logError('no space context');
      return;
    }
    this.spaceNav
      .navigateForwardToSpacePage(this.space, 'list/buy/groceries')
      .catch(
        this.errorLogger.logErrorHandler(
          'Failed to navigate to Groceries list',
        ),
      );
  }

  private applyFilter(): void {
    const allListItems = this.allListItems();
    let doneFilter = this.doneFilter();
    if (!doneFilter) {
      if (
        !allListItems?.length ||
        allListItems?.some((li) => li.brief.status !== 'done')
      ) {
        this.doneFilter.set('active');
      } else {
        this.doneFilter.set('all');
      }
      // Re-read so the very first filter run uses the defaulted value instead
      // of `undefined` (which matched no branch and rendered an empty list
      // until the next applyFilter() call).
      doneFilter = this.doneFilter();
    }
    // On watch lists the persisted "Hide watched" footer toggle additionally
    // filters out watched (done) movies, on top of the All/Active/Completed
    // segment.
    const hideWatched = this.$listType() === 'watch' && this.isHideWatched();
    const filtered =
      allListItems?.filter(
        (li) =>
          (doneFilter === 'all' ||
            (doneFilter === 'completed' && li.brief.status === 'done') ||
            (doneFilter === 'active' && li.brief.status !== 'done')) &&
          !(hideWatched && li.brief.status === 'done'),
      ) || [];
    this.listItems.set([...filtered, ...this.addingItems]);
    if (this.focusItemID && filtered.some((item) => item.brief.id === this.focusItemID)) {
      afterNextRender(() => {
        const element = document.getElementById(`list-item-${this.focusItemID}`);
        element?.scrollIntoView({ block: 'center' });
        element?.focus();
      }, { injector: this.injector });
    }
  }

  // protected onListInfoChanged(): void {
  // 	super.onListInfoChanged();
  // 	if (this.listInfo) {
  // 		if (this.listInfo.id) {
  // 			if (!this.listItems && this.listInfo.itemsCount) {
  // 				this.listItems = [];
  // 				for (let i = 0; i < this.listInfo.itemsCount; i += 1) {
  // 					this.listItems.push(undefined);
  // 				}
  // 			}
  // 			const list$ = this.shelfService.pop('list$') as Observable<IListDto>;
  // 			console.log('list$:', list$);
  // 			if (list$) {
  // 				this.processList$(this.listInfo.id, list$);
  // 			} else {
  // 				this.subscribeForListChanges(this.listInfo.id);
  // 			}
  // 		} else {
  // 			this.shortListId = this.listInfo.shortId;
  // 			if (this.shortCommuneInfo && !this.listInfo.id) {
  // 				this.createVirtualListItems(this.shortCommuneInfo);
  // 			}
  // 		}
  // 	}
  // }

  // protected setDefaultBackUrl(page?: DefaultBackPage, params?: { member?: string }): void {
  // 	if (this.appService.appId === 'listus') {
  // 		this.defaultBackUrl = CommuneTopPage.lists;
  // 	} else {
  // 		super.setDefaultBackUrl(page, params);
  // 	}
  // }

  // private createVirtualListItems(communeShortInfo: IShortCommuneInfo): void {
  // 	console.log('ListPage.createVirtualListItems()', communeShortInfo);
  // 	if (!this.shortListId) {
  // 		throw new Error('!this.shortListId');
  // 	}
  // 	const listDto = this.virtualRecords.createVirtualListDto(this.shortListId, communeShortInfo);
  // 	this.setList(listDto);
  // }

  // private createListItemCommandParams(item?: IListItemInfo): IListItemsCommandParams {
  // 	if (!this.listDto) {
  // 		throw new Error(`Page have no list DTO object, shortId=${this.shortListId}`);
  // 	}
  // 	if (!this.commune) {
  // 		throw new Error('!this.commune');
  // 	}
  // 	return {
  // 		commune: this.commune,
  // 		list: { dto: this.listDto, shortId: this.shortListId },
  // 		items: item ? [item] : [],
  // 	};
  // }
}
