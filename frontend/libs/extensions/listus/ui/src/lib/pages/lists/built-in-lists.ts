import { SpaceType } from '@sneat/core';
import {
  IListBrief,
  IListGroup,
  ListType,
} from '@sneat/extension-listus-contract';

// Built-in default list groups shown for a space, for instant UX before/alongside
// the lists persisted on the space DBO. Personal and family spaces both
// get To Buy / To Do; other space types have no built-ins. Shared by the lists
// page and the listus space menu so they stay consistent.
export function builtInListGroups(spaceType?: SpaceType): IListGroup[] {
  if (spaceType !== 'family' && spaceType !== 'personal') {
    return [];
  }
  return [
    {
      id: 'buy',
      type: 'buy',
      title: 'To Buy',
      lists: [
        { id: 'groceries', type: 'buy', emoji: '🛒', title: 'Groceries' },
        { id: 'wholesale', type: 'buy', emoji: '🛒', title: 'Wholesale' },
      ],
    },
    {
      id: 'to-do',
      type: 'do',
      title: 'To Do',
      lists: [{ id: 'chores', type: 'do', emoji: '🧹', title: 'Chores' }],
    },
    {
      id: 'watch',
      type: 'watch',
      title: 'To Watch',
      lists: [{ id: 'movies', type: 'watch', emoji: '📽️', title: 'Movies' }],
    },
  ];
}

/** How a group of lists of one type is titled on the lists page. */
const listTypeGroups: Readonly<
  Record<ListType, { readonly title: string; readonly emoji: string }>
> = {
  buy: { title: 'To Buy', emoji: '🛒' },
  do: { title: 'To Do', emoji: '✅' },
  watch: { title: 'To Watch', emoji: '📽️' },
  read: { title: 'To Read', emoji: '📚' },
  cook: { title: 'Recipes', emoji: '🍳' },
  recipes: { title: 'Recipes', emoji: '🍳' },
  rsvp: { title: 'RSVP', emoji: '💌' },
  general: { title: 'Lists', emoji: '📋' },
  other: { title: 'Other lists', emoji: '📋' },
};

/** The title and emoji of the group that holds lists of `type`. */
export function listTypeGroup(type: ListType): {
  readonly title: string;
  readonly emoji: string;
} {
  return listTypeGroups[type] ?? { title: type, emoji: '📋' };
}

/**
 * The emoji a list shows: its own, else its type's. A created list has no
 * emoji of its own ("Emoji is optional, by default uses emoji of the list
 * type": ListBase in the listus backend).
 */
export function listEmoji(list: {
  readonly emoji?: string;
  readonly type: ListType;
}): string {
  return list.emoji || listTypeGroup(list.type).emoji;
}

/**
 * The list types a user can create a list of from the lists page, in the
 * order they are offered.
 */
export const creatableListTypes: readonly ListType[] = ['do', 'buy', 'watch'];

/** Converts the canonical extension-owned list summary into display groups. */
export function listGroupsFromBriefs(
  briefs: Readonly<Record<string, IListBrief>>,
): IListGroup[] {
  const groups = new Map<ListType, IListGroup>();
  Object.entries(briefs)
    .sort(([, a], [, b]) => (a.title || '').localeCompare(b.title || ''))
    .forEach(([qualifiedID, brief]) => {
      const separator = qualifiedID.indexOf('!');
      const type = brief.type;
      if (!type || separator <= 0 || qualifiedID.slice(0, separator) !== type) {
        return;
      }
      const shortID = qualifiedID.slice(separator + 1);
      if (!shortID) return;
      let group = groups.get(type);
      if (!group) {
        group = { id: type, type, ...listTypeGroup(type), lists: [] };
        groups.set(type, group);
      }
      group.lists?.push({
        ...brief,
        id: shortID,
        shortId: shortID,
        type,
      });
    });
  return [...groups.values()];
}

/**
 * The "New list" form's types: the common ones, plus `selected` when a
 * group's "+" picked a type outside them (e.g. Recipes in a family space).
 */
export function listTypeOptions(selected: ListType): readonly ListType[] {
  return creatableListTypes.includes(selected)
    ? creatableListTypes
    : [...creatableListTypes, selected];
}

/** Whether a space whose lists were read has none at all. */
export function hasNoLists(
  loaded: boolean,
  groups: readonly IListGroup[] | undefined,
): boolean {
  return loaded && !(groups || []).some((group) => group.lists?.length);
}
