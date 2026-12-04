import { backendTarget, backendUrl, DEFAULT_BACKEND, OVERRIDE_KEY } from '../config/backend';

describe('backend config', () => {
  afterEach(() => window.localStorage.clear());

  it('builds the kube-apiserver service proxy URL', () => {
    expect(backendUrl('/api/items', DEFAULT_BACKEND)).toBe(
      '/k8s/clusters/local/api/v1/namespaces/workbench/services/http:workbench:8080/proxy/api/items'
    );
  });

  it('uses the default target without an override', () => {
    expect(backendTarget()).toStrictEqual(DEFAULT_BACKEND);
  });

  it('merges a localStorage override', () => {
    window.localStorage.setItem(OVERRIDE_KEY, JSON.stringify({ namespace: 'workbench-dev' }));
    expect(backendTarget()).toStrictEqual({ ...DEFAULT_BACKEND, namespace: 'workbench-dev' });
  });

  it('ignores a malformed override', () => {
    window.localStorage.setItem(OVERRIDE_KEY, '{nope');
    expect(backendTarget()).toStrictEqual(DEFAULT_BACKEND);
  });
});
