import { IListGroup, ListType } from '@sneat/extension-listus-contract';
import {
  builtInListGroups,
  creatableListTypes,
  hasNoLists,
  listEmoji,
  listGroupsFromBriefs,
  listTypeGroup,
  listTypeOptions,
} from './built-in-lists';

describe('builtInListGroups', () => {
  it.each(['personal', 'family'] as const)(
    'provides starter lists for a %s space',
    (spaceType) => {
      expect(builtInListGroups(spaceType)).toEqual(
        expect.arrayContaining([
          expect.objectContaining({ type: 'buy' }),
          expect.objectContaining({ type: 'do' }),
        ]),
      );
    },
  );

  it('does not treat unrelated group spaces as personal', () => {
    expect(builtInListGroups('group')).toEqual([]);
  });
});

describe('listGroupsFromBriefs', () => {
  const created = {
    createdAt: { seconds: 1, nanoseconds: 0 },
    createdBy: 'u1',
  };

  it('groups canonical extension-owned briefs and keeps short route IDs', () => {
    expect(
      listGroupsFromBriefs({
        'do!payments': { ...created, type: 'do', title: 'Payments' },
        'buy!food': { ...created, type: 'buy', title: 'Food' },
      }),
    ).toEqual([
      {
        id: 'buy',
        type: 'buy',
        title: 'To Buy',
        emoji: '🛒',
        lists: [
          expect.objectContaining({
            id: 'food',
            shortId: 'food',
            title: 'Food',
          }),
        ],
      },
      {
        id: 'do',
        type: 'do',
        title: 'To Do',
        emoji: '✅',
        lists: [
          expect.objectContaining({
            id: 'payments',
            shortId: 'payments',
            title: 'Payments',
          }),
        ],
      },
    ]);
  });

  it('ignores malformed or mismatched qualified IDs', () => {
    expect(
      listGroupsFromBriefs({
        missing: { ...created, type: 'do', title: 'Missing separator' },
        'buy!wrong': { ...created, type: 'do', title: 'Wrong type' },
      }),
    ).toEqual([]);
  });
});

describe('listTypeGroup', () => {
  it('titles every creatable list type', () => {
    for (const type of creatableListTypes) {
      expect(listTypeGroup(type).title).toMatch(/^To /);
    }
  });

  it('falls back to the type for an unknown one', () => {
    expect(listTypeGroup('nope' as never)).toEqual({
      title: 'nope',
      emoji: '📋',
    });
  });
});

describe('listTypeOptions', () => {
  it('offers the common types', () => {
    expect(listTypeOptions('do')).toEqual(['do', 'buy', 'watch']);
  });

  it("adds a group's own type that is not a common one", () => {
    expect(listTypeOptions('cook')).toEqual(['do', 'buy', 'watch', 'cook']);
  });
});

describe('hasNoLists', () => {
  it('is false until the lists were read', () => {
    expect(hasNoLists(false, [])).toBe(false);
  });

  it('is true for a read space with only empty groups', () => {
    expect(hasNoLists(true, undefined)).toBe(true);
    expect(hasNoLists(true, [{ id: 'do', type: 'do', lists: [] }])).toBe(true);
  });

  it('is false once any group has a list', () => {
    expect(
      hasNoLists(true, [
        { id: 'buy', type: 'buy', lists: [{ id: 'x', type: 'buy' }] },
      ] as IListGroup[]),
    ).toBe(false);
  });
});

describe('listEmoji', () => {
  it("shows a list's own emoji", () => {
    expect(listEmoji({ type: 'do', emoji: '🧹' })).toBe('🧹');
  });

  it("falls back to its type's emoji for a created list", () => {
    expect(listEmoji({ type: 'do' })).toBe('✅');
    expect(listEmoji({ type: 'buy', emoji: '' })).toBe('🛒');
    expect(listEmoji({ type: 'watch' })).toBe('📽️');
  });

  it('falls back to the generic list emoji for an unknown type', () => {
    expect(listEmoji({ type: 'unknown' as ListType })).toBe('📋');
  });
});
