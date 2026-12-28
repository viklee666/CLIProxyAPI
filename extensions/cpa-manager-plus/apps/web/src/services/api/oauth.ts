/**
 * OAuth 与设备码登录相关 API
 */

import type { AuthFileItem, AuthFilesResponse } from '@/types/authFile';
import { apiClient } from './client';

export type BuiltInOAuthProvider =
  | 'codex'
  | 'anthropic'
  | 'antigravity'
  | 'kimi'
  | 'xai';
export type OAuthProvider = BuiltInOAuthProvider | (string & {});

export interface OAuthStartResponse {
  url: string;
  state?: string;
  flow?: string;
}

export interface SIWCTarget extends AuthFileItem {
  siwc_bind_supported?: boolean;
  use_siwc?: boolean;
  siwc_status?: string;
}

export interface OAuthCallbackResponse {
  status: 'ok';
}

const WEBUI_SUPPORTED: string[] = ['codex', 'anthropic', 'antigravity', 'xai'];

export const oauthApi = {
  startAuth: (provider: OAuthProvider) => {
    const params: Record<string, string | boolean> = {};
    if (WEBUI_SUPPORTED.includes(provider)) {
      params.is_webui = true;
    }
    return apiClient.get<OAuthStartResponse>(`/${provider}-auth-url`, {
      params: Object.keys(params).length ? params : undefined,
    });
  },

  getAuthStatus: (state: string) =>
    apiClient.get<{ status: 'ok' | 'wait' | 'error'; error?: string }>(`/get-auth-status`, {
      params: { state },
    }),

  submitCallback: (provider: OAuthProvider, redirectUrl: string) => {
    return apiClient.post<OAuthCallbackResponse>('/oauth-callback', {
      provider,
      redirect_url: redirectUrl,
    });
  },

  listSIWCTargets: async (): Promise<SIWCTarget[]> => {
    const response = await apiClient.getV8<AuthFilesResponse>('/v8/management/credentials', {
      params: { view: 'detail', page: 1, page_size: 500 },
    });
    return response.files.filter(
      (file): file is SIWCTarget =>
        String(file.type ?? file.provider ?? '').toLowerCase() === 'codex' &&
        file.siwc_bind_supported === true
    );
  },

  startSIWCBind: (name: string) =>
    apiClient.postV8<OAuthStartResponse>('/v8/management/oauth/siwc/bind', { name }),

  submitSIWCCallback: (redirectUrl: string) =>
    apiClient.postV8<OAuthCallbackResponse>('/v8/management/oauth/callback', {
      provider: 'codex',
      redirect_url: redirectUrl,
    }),
};
