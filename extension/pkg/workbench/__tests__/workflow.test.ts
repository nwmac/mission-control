import type { ProjectFlow, WorkflowStatus, WorkIssue } from '../composables/useBackend';
import {
  countBy, inStatus, isStuck, LEFT_OUT, mappingRows, mappingSpec, statusColors, statusId, suggestStatus, workflowProblem
} from '../utils/workflow';

const statuses = ([['triage', 'Triage', 'waiting'], ['backlog', 'Backlog', 'waiting'], ['working', 'Working', 'active'], ['review', 'Review', 'active'], ['qa', 'QA', 'active'], ['done', 'Done', 'done']] as const)
  .map(([id, name, kind]): WorkflowStatus => ({
    id, name, kind
  }));
const issue = (number: number, status: string, since: string, more = {}) => ({
  number, status, since, state: 'open', ...more
}) as WorkIssue;

describe('suggestions', () => {
  it.each([
    ['To Triage', 'triage'], ['New', 'triage'], ['To-Do', 'backlog'], ['Todo', 'backlog'], ['Up Next', 'backlog'], ['Ready', 'backlog'],
    ['In Progress', 'working'], ['🏗 In progress', 'working'], ['In Review', 'review'], ['Ready for review', 'review'], ['PR', 'review'],
    ['To Test', 'qa'], ['QA Review', 'qa'], ['Ready for QA', 'qa'], ['Closed', 'done'], ['DONE', 'done'], ['Merged', 'done'],
    ['Blocked', undefined], ['Renewal', undefined], ['Epics', undefined],
  ])('%s is %s', (name, id) => expect(suggestStatus(name, statuses)).toBe(id));

  it('only suggests what the workflow has', () => {
    const short = [statuses[2], {
      id: 'x', name: 'Out the door', kind: 'done' as const
    }];

    expect(suggestStatus('In Review', short)).toBeUndefined();
    expect(suggestStatus('out the door', short)).toBe('x');
  });
});

describe('mapping', () => {
  const option = (id: string, name: string) => ({
    id, name, color: 'RED'
  });
  const flow = {
    statuses,
    field:   'Status',
    fields:  [{ name: 'Status', options: [option('1', 'In Progress'), option('2', 'Epics'), option('3', 'Done'), option('4', 'Blocked'), option('5', 'To Test')] }, { name: 'Phase', options: [option('9', 'QA')] }],
    options: [
      {
        ...option('1', 'In Progress'), status: 'review', leftOut: false, source: 'saved'
      }, {
        ...option('2', 'Epics'), status: '', leftOut: true, source: 'saved'
      },
      {
        ...option('3', 'Done'), status: 'done', leftOut: false, source: 'name'
      }, {
        ...option('4', 'Blocked'), status: '', leftOut: false, source: ''
      },
      {
        ...option('5', 'To Test'), status: '', leftOut: false, source: ''
      },
    ],
  } as unknown as ProjectFlow;

  it('keeps what is mapped, and suggests the rest', () => {
    expect(mappingRows(flow, 'Status').map((r) => [r.status, r.suggested])).toStrictEqual([['review', false], [LEFT_OUT, false], ['done', false], ['', false], ['qa', true]]);
    expect(mappingRows(flow, 'Phase').map((r) => [r.status, r.suggested])).toStrictEqual([['qa', true]]);
  });

  it('saves decisions only', () => {
    const spec = mappingSpec('Status', mappingRows(flow, 'Status'), 'triage', '');

    expect(spec.statuses).toStrictEqual([
      {
        option: 'In Progress', optionID: '1', status: 'review'
      }, { option: 'Epics', optionID: '2' }, {
        option: 'Done', optionID: '3', status: 'done'
      }, {
        option: 'To Test', optionID: '5', status: 'qa'
      },
    ]);
    expect([spec.noStatus, spec.notOnBoard]).toStrictEqual(['triage', null]);
  });
});

describe('workflow', () => {
  const now = Date.parse('2026-12-01T12:00:00Z');

  it('has distinct colours, done always the same', () => {
    const c = statusColors(statuses);

    expect(new Set(Object.values(c)).size).toBe(6);
    expect(statusColors([statuses[0], statuses[5]]).done).toBe(c.done);
  });

  it('only active open work gets stuck', () => {
    expect([
      issue(1, 'working', '2026-11-17T12:00:00Z'), issue(2, 'working', '2026-11-17T13:00:00Z'), issue(3, 'backlog', '2025-01-01T00:00:00Z'), issue(4, 'done', '2025-01-01T00:00:00Z'), issue(5, '', '2025-01-01T00:00:00Z'),
    ].map((i) => isStuck(i, statuses, now))).toStrictEqual([true, false, false, false, false]);
  });

  it('counts and sorts', () => {
    const list = [issue(1, 'qa', '2026-11-02T00:00:00Z'), issue(2, 'qa', '2026-11-01T00:00:00Z'), issue(3, 'done', '2026-11-01T00:00:00Z'), issue(4, 'done', '2026-11-02T00:00:00Z'), issue(5, '', '2026-11-02T00:00:00Z')];

    expect(countBy(list)).toStrictEqual({ qa: 2, done: 2 });
    expect(inStatus(list, statuses[4]).map((i) => i.number)).toStrictEqual([2, 1]);
    expect(inStatus(list, statuses[5]).map((i) => i.number)).toStrictEqual([4, 3]);
  });

  it('makes new IDs', () => {
    expect(statusId('In QA!', [])).toBe('in-qa');
    expect(statusId('QA', ['qa', 'qa-2'])).toBe('qa-3');
    expect(statusId('检查', [])).toBe('status');
  });

  it('finds problems', () => {
    expect(workflowProblem(statuses)).toBeUndefined();
    expect(workflowProblem([...statuses, { name: ' qa ', kind: 'active' }])).toBe('sameName');
    expect(workflowProblem([...statuses, { name: ' ', kind: 'active' }])).toBe('emptyName');
    expect(workflowProblem(statuses.slice(0, 5))).toBe('noDone');
    expect(workflowProblem(statuses.slice(5))).toBe('onlyDone');
  });
});
