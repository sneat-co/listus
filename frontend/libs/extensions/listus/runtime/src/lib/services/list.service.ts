import { HttpParams } from '@angular/common/http';
import { Injectable, inject, Injector } from '@angular/core';
import {
  Firestore as AngularFirestore,
  CollectionReference,
  DocumentReference,
  collection,
  doc,
} from 'firebase/firestore';
import { SneatApiService, SneatFirestoreService } from '@sneat/api';
import { ISpaceContext } from '@sneat/space-models';
import { ModuleSpaceItemService } from '@sneat/space-services';
import { Observable, throwError } from 'rxjs';
import { map } from 'rxjs/operators';
import {
  AddMovieToWatchlistRequest,
  AddMovieToWatchlistResponse,
  IListBrief,
  IListContext,
  IListDbo,
  IListusSpaceDbo,
  ListType,
  ICreateListItemsRequest,
  ICreateListRequest,
  IDeleteListItemsRequest,
  IdentifyMoviesRequest,
  IdentifyMoviesResponse,
  IListItemResult,
  IListItemsCommandParams,
  IReorderListItemsRequest,
  ISetListItemsIsComplete,
  ISaveListItemDateTaskRequest,
  ISaveListItemDateTaskResponse,
  ResolveMovieRequest,
  ResolveMovieResponse,
  SearchMoviesRequest,
  SearchMoviesResponse,
  SetListItemWatchWithRequest,
  IApplyListTemplateRequest,
  IApplyListTemplateResult,
} from '@sneat/extension-listus-contract';
import { listShortID } from '../list-id';
import {
  ShoppingPrice,
  ShoppingPriceEditRequest,
  ShoppingPriceSaveOutcome,
  estimateShoppingLine,
  estimateShoppingList,
  formatShoppingMoney,
  hasAmbiguousShoppingPriceComma,
  parseShoppingPrice,
  shoppingPriceInput,
  shoppingQuantity,
  shoppingUnit,
} from '../shopping-estimate';

@Injectable()
export class ListService extends ModuleSpaceItemService<IListBrief, IListDbo> {
  public readonly shoppingPrices = {
    estimateShoppingLine,
    estimateShoppingList,
    formatShoppingMoney,
    hasAmbiguousShoppingPriceComma,
    parseShoppingPrice,
    shoppingPriceInput,
    shoppingQuantity,
    shoppingUnit,
  };
  private readonly listusSpaceRecords: SneatFirestoreService<
    IListusSpaceDbo,
    IListusSpaceDbo
  >;

  constructor() {
    const afs = inject(AngularFirestore);
    const sneatApiService = inject(SneatApiService);
    const injector = inject(Injector);
    super(injector, 'listus', 'lists', afs, sneatApiService);
    this.listusSpaceRecords = new SneatFirestoreService(injector);
  }

  public observeSpaceLists(
    spaceID: string,
  ): Observable<Readonly<Record<string, IListBrief>>> {
    const extensionRecords = collection(
      this.spacesCollection,
      spaceID,
      'ext',
    ) as CollectionReference<IListusSpaceDbo>;
    return this.listusSpaceRecords
      .watchByID(extensionRecords, 'listus')
      .pipe(map((record) => record.dbo?.lists || {}));
  }

  /**
   * Creates a list (`listus/create_list`). The backend answers with the new
   * list's canonical `${type}!${shortID}` ID only; the returned context has
   * the route-facing short ID (`list/:listType/:listID`) and a brief built
   * from the request, so a caller can open the new list at once.
   */
  public createList(
    request: Pick<ICreateListRequest, 'spaceID' | 'type' | 'title'>,
  ): Observable<IListContext> {
    return this.sneatApiService
      .post<{ readonly id: string }>('listus/create_list', request)
      .pipe(
        map((response) => {
          if (!response?.id) {
            throw new Error('create_list response has no list id');
          }
          const id = listShortID(response.id, request.type);
          const brief = {
            type: request.type,
            title: request.title,
          } as IListBrief;
          return { id, type: request.type, brief } as IListContext;
        }),
      );
  }

  public deleteList(space: ISpaceContext, listId: string): Observable<void> {
    if (space.type === 'family' && listId === 'groceries') {
      return throwError(
        () => 'groceries list is not removable for family team',
      );
    }
    return this.sneatApiService.delete(
      `lists/delete_list?space=${space.id}&id=${listId}`,
    );
  }

  public reorderListItems(request: IReorderListItemsRequest): Observable<void> {
    return this.sneatApiService.post(`listus/list_items_reorder?`, request);
  }

  private getFullListID(type: ListType, shortID: string): string {
    return `${type}!${shortID}`;
  }

  public createListItems(
    params: IListItemsCommandParams,
  ): Observable<IListItemResult> {
    if (!params.list.type) {
      return throwError(() => 'list is of unknown type: ' + params.list.type);
    }
    const request: ICreateListItemsRequest = {
      spaceID: params.space.id,
      listID: params.list.id,
      // listType: params.list.type,
      items: params.items,
    };
    return this.sneatApiService.post('listus/list_items_create', request);
  }

  public saveShoppingPrice(request: ShoppingPriceEditRequest): Observable<ShoppingPriceSaveOutcome> {
    return this.sneatApiService.post<{
      readonly items?: readonly ({ readonly id: string } & ShoppingPrice)[];
      readonly alreadyApplied?: object;
    }>('listus/list_items_create', request).pipe(map((response) => {
      const currentItem = response?.items?.find((item) => item.id === request.priceEdit.itemID);
      if (response?.alreadyApplied) {
        if (!currentItem) {
          return 'item-removed';
        }
        const { price } = request.priceEdit;
        if (currentItem.currency !== price.currency ||
          currentItem.regularUnitPriceMinor !== price.regularUnitPriceMinor) {
          return 'superseded';
        }
      } else if (!currentItem) {
        throw new Error('The shopping price was not saved');
      }
      return undefined;
    }));
  }

  public applyListTemplate(
    request: IApplyListTemplateRequest,
  ): Observable<IApplyListTemplateResult> {
    return this.sneatApiService.post<IApplyListTemplateResult>(
      'listus/list_templates_apply',
      request,
    );
  }

  public setListItemsIsCompleted(
    request: ISetListItemsIsComplete,
  ): Observable<void> {
    const url = 'listus/list_items_set_is_done';
    return this.sneatApiService.post(url, request);
  }

  public saveListItemDateTask(
    request: ISaveListItemDateTaskRequest,
  ): Observable<ISaveListItemDateTaskResponse> {
    return this.sneatApiService.post('listus/item_date_task_save', request);
  }

  public deleteListItems(request: IDeleteListItemsRequest): Observable<void> {
    return this.sneatApiService.delete(
      `listus/list_items_delete?`,
      new HttpParams({
        fromObject: {
          spaceID: request.spaceID,
          // listType: request.listType,
          listID: request.listID,
        },
      }),
      { itemIDs: request.itemIDs },
    );
  }

  public getListById(
    space: ISpaceContext,
    listType: ListType,
    listID: string,
  ): Observable<IListContext> {
    const id = this.getFullListID(listType, listID);
    const listDocRef = this.listDocRef(space.id, id);
    return this.sfs.getByDocRef(listDocRef).pipe(
      map((listContext) => {
        return this.onListSnapshot(space, listID, listType, listContext.dbo);
      }),
    );
  }

  // Read-only TMDB proxy - no spaceID needed (see backend/api4listus/http_movie_search.go).
  public searchMovies(
    request: SearchMoviesRequest,
  ): Observable<SearchMoviesResponse> {
    return this.sneatApiService.post('listus/movies/search', request);
  }

  // Read-only TMDB proxy - no spaceID needed (see backend/api4listus/http_movie_resolve.go).
  public resolveMovie(
    request: ResolveMovieRequest,
  ): Observable<ResolveMovieResponse> {
    return this.sneatApiService.post('listus/movies/resolve', request);
  }

  // Identifies movies from a vague natural-language description via AI title
  // guesses grounded through TMDB search. Read-only proxy like search/resolve
  // - no spaceID needed (see backend/api4listus/http_movie_identify.go).
  public identifyMovies(
    request: IdentifyMoviesRequest,
  ): Observable<IdentifyMoviesResponse> {
    return this.sneatApiService.post('listus/movies/identify', request);
  }

  // Resolves the movie server-side (by tmdbID or query) and appends it, fully
  // enriched, to the watch list given by request.listID - or to the space's
  // canonical watch!movies list when listID is omitted, auto-creating that
  // standard list on first use (see backend/facade4listus/movie_watch.go).
  public addMovieToWatchlist(
    request: AddMovieToWatchlistRequest,
  ): Observable<AddMovieToWatchlistResponse> {
    return this.sneatApiService.post('listus/movies/add_to_watchlist', request);
  }

  public setListItemWatchWith(
    request: SetListItemWatchWithRequest,
  ): Observable<void> {
    const params = new HttpParams({
      fromObject: {
        spaceID: request.spaceID,
        listID: request.listID,
      },
    });
    return this.sneatApiService.post(
      `listus/list_items_set_watch_with?${params.toString()}`,
      { item: request.item, watchWith: request.watchWith },
    );
  }

  private readonly onListSnapshot = (
    space: ISpaceContext,
    id: string,
    type: ListType,
    dbo?: IListDbo | null,
  ): IListContext => ({
    id,
    type,
    dbo,
    brief: dbo,
    space,
  });

  private listDocRef(
    spaceID: string,
    listID: string,
  ): DocumentReference<IListDbo> {
    const listsCollection = collection(
      this.afs,
      'spaces',
      spaceID,
      'ext',
      'listus',
      'lists',
    );
    return doc(listsCollection, listID) as DocumentReference<IListDbo>;
  }
}
