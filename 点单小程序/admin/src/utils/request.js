import axios from 'axios';
import store from '@/store';
import { APP_CONFIG } from '@/config';
import { logger } from './logger';
const request = axios.create({ baseURL: APP_CONFIG.apiBase, timeout: APP_CONFIG.timeout });
request.interceptors.request.use(config => {
  const token = store.getters['UBD/getUserToken'];
  if (token) config.headers.Authorization = `Bearer ${token}`;
  return config;
});
request.interceptors.response.use(
  response => {
    if (!response.data || response.data.code !== 200) {
      return Promise.reject(new Error((response.data && response.data.msg) || '请求失败'));
    }
    return response.data.data;
  },
  error => {
    const response = error.response;
    const url = (error.config && error.config.url) || '';
    const isAuthProbe = /\/admin\/(login|session)(\?|$)/.test(url);
    if (response && response.status === 401 && !isAuthProbe) {
      store.commit('UBD/clearAuthSession');
      window.dispatchEvent(new Event('suxu:unauthorized'));
    }
    logger.warn('request', 'response', '管理接口请求失败');
    const timedOut = error.code === 'ECONNABORTED' || /timeout/i.test(error.message || '');
    let message = response && response.data && response.data.msg;
    if (!message) {
      if (timedOut) message = '请求超时，服务器可能已处理。请刷新当前数据确认后再重试。';
      else if (!response) message = '网络连接失败，请检查网络后重试。';
      else if (response.status === 413) message = '上传内容过大，请压缩图片后重试。';
      else if (response.status >= 500) message = '服务暂时不可用，请稍后重试。';
      else message = '请求未成功，请检查填写内容后重试。';
    }
    const e = new Error(message);
    e.status = response && response.status;
    e.kind = timedOut ? 'timeout' : response ? 'http' : 'network';
    return Promise.reject(e);
  }
);
export default request;
