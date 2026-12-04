import { parseRepository, planSpec, resourceNames, withReleaseDate } from '../utils/resources';
import { resourceUrl } from '../config/backend';
import { toBackendError } from '../composables/useBackend';

describe('workbench resources', () => {
  it.each([
    'https://github.com/rancher/dashboard', 'https://github.com/rancher/dashboard/', 'https://github.com/rancher/dashboard.git',
    'https://github.com/rancher/dashboard/tree/master/shell', 'https://www.github.com/rancher/dashboard', 'github.com/rancher/dashboard',
    'git@github.com:rancher/dashboard.git', ' rancher/dashboard ',
  ])('accepts %s', (raw) => expect(parseRepository(raw)).toStrictEqual({ owner: 'rancher', name: 'dashboard' }));

  it.each(['', 'rancher', 'https://gitlab.com/a/b', 'https://github.com/rancher', 'github.com/rancher', 'a b/c', 'a/b/c', 'https://evilgithub.com/a/b'])('rejects "%s"', (raw) => expect(parseRepository(raw)).toBeUndefined());

  it('makes valid names', () => {
    expect(resourceNames('My.App', 'acme-My.App').slice(0, 3)).toStrictEqual(['my-app', 'acme-my-app', 'acme-my-app-2']);
    expect(resourceNames('***')[0]).toBe('item');
    resourceNames(`${ 'x'.repeat(49) }--y`).forEach((n) => expect(n).toMatch(/^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/));
  });

  it('removes the other mode when switching', () => {
    const plan = {
      name: ' P ', description: '', mode: 'combined' as const, featureCompleteDays: 20, bugCompleteDays: 10, codeCompleteDays: 8, codeFreezeDays: 3, overrides: {}
    };

    expect(planSpec(plan, true)).toStrictEqual({
      displayName: 'P', description: null, mode: 'combined', featureCompleteDays: null, bugCompleteDays: null, codeCompleteDays: 8, codeFreezeDays: 3, overrides: null
    });
    expect(JSON.parse(JSON.stringify(planSpec(plan)))).not.toHaveProperty('bugCompleteDays');
  });

  it('writes the schedules of kinds of releases, and removes those that are gone', () => {
    const patch = {
      mode: 'combined' as const, featureCompleteDays: 9, bugCompleteDays: 9, codeCompleteDays: 2, codeFreezeDays: 1
    };
    const plan = {
      ...patch, name: 'P', description: '', overrides: { patch }
    };

    expect(planSpec(plan, true).overrides).toStrictEqual({
      major: null,
      minor: null,
      patch: {
        mode: 'combined', featureCompleteDays: null, bugCompleteDays: null, codeCompleteDays: 2, codeFreezeDays: 1
      }
    });
    expect(JSON.parse(JSON.stringify(planSpec(plan))).overrides).toStrictEqual({
      patch: {
        mode: 'combined', codeCompleteDays: 2, codeFreezeDays: 1
      }
    });
  });

  it('sets, replaces and clears the dates of a milestone', () => {
    const a = { milestone: 'a', date: '2026-12-16' };
    const b = { milestone: 'b', date: '2027-01-01' };

    expect(withReleaseDate([a], 'b', { date: '2027-01-01' })).toStrictEqual([a, b]);
    expect(withReleaseDate([a, b], 'a', {
      date: '2028-01-01', codeFreeze: '2027-12-20', bugComplete: undefined
    })).toStrictEqual([b, {
      milestone: 'a', date: '2028-01-01', codeFreeze: '2027-12-20'
    }]);
    expect(withReleaseDate([a, b], 'a', { codeFreeze: '2027-12-20' })).toStrictEqual([b, { milestone: 'a', codeFreeze: '2027-12-20' }]);
    expect(withReleaseDate([a, b], 'a', null)).toStrictEqual([b]);
    expect(withReleaseDate([a, b], 'a', { date: undefined })).toStrictEqual([b]);
  });

  it('targets the namespace of the backend', () => {
    expect(resourceUrl('softwareprojects', 'x')).toBe('/k8s/clusters/local/apis/workbench.cattle.io/v1alpha1/namespaces/workbench/softwareprojects/x');
  });

  it('understands Kubernetes errors', () => {
    expect(toBackendError({
      kind: 'Status', status: 'Failure', code: 409, message: 'conflict'
    })).toMatchObject({ status: 409, message: 'conflict' });
  });
});
