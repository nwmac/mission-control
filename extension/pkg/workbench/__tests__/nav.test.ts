import type { RouteLocationNormalized } from 'vue-router';
import { keepProject, projectIdOf } from '../config/nav';

const page = (query = {}, product = 'workbenchproject') => ({
  path: '/workbenchproject/c/_/x', query, hash: '', meta: { product }
}) as unknown as RouteLocationNormalized;

function go(to: RouteLocationNormalized, from = page({}, 'other')) {
  const next = jest.fn();

  (keepProject as (...args: unknown[]) => void)(to, from, next);

  return next.mock.calls[0][0];
}

describe('project navigation', () => {
  beforeEach(() => window.sessionStorage.clear());

  it('only accepts resource names', () => {
    expect(projectIdOf(page({ project: 'my-app.2' }))).toBe('my-app.2');
    ['-a', 'a-', 'A', 'a/../b', 'a b', ''].forEach((project) => expect(projectIdOf(page({ project }))).toBeUndefined());
  });

  it('leaves other products and complete links alone', () => {
    expect(go(page({}, 'explorer'))).toBeUndefined();
    expect(go(page({ project: '3' }))).toBeUndefined();
  });

  it('carries the project across side nav links, including other extensions pages', () => {
    expect(go(page({ tab: 'a' }), page({ project: '3' }))).toMatchObject({ query: { tab: 'a', project: '3' } });
  });

  it('falls back to the last project in this tab, then to the project cards', () => {
    expect(go(page())).toMatchObject({ name: 'workbench' });
    go(page({ project: '7' }));
    expect(go(page())).toMatchObject({ query: { project: '7' } });
  });
});
