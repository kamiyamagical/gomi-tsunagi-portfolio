export type * from './api-types';
import { authGeneration } from './auth-generation';

export class APIError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}
export async function api<T>(
  path: string,
  options: RequestInit & { notifyUnauthorized?: boolean } = {},
): Promise<T> {
  const generation = authGeneration();
  const { notifyUnauthorized = true, ...request } = options;
  const res = await fetch(`/api/v1${path}`, {
    ...request,
    credentials: 'same-origin',
    cache: 'no-store',
    headers: { ...options.headers },
  });
  if (!res.ok) {
    let message = '通信に失敗しました。再度お試しください。';
    try {
      const body = (await res.json()) as { message?: string };
      message = body.message || message;
    } catch {
      /* retain safe message */
    }
    if (
      res.status === 401 &&
      notifyUnauthorized &&
      !options.signal?.aborted &&
      generation === authGeneration()
    ) {
      window.dispatchEvent(
        new CustomEvent('session-expired', { detail: { generation } }),
      );
    }
    throw new APIError(res.status, message);
  }
  return res.json() as Promise<T>;
}
