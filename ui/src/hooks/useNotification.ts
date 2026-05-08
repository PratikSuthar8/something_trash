export const useNotification = () => {
  const notifySuccess = (msg: string) => console.log('✅', msg);
  const notifyError = (msg: string) => console.error('❌', msg);
  const notifyInfo = (msg: string) => console.info('ℹ️', msg);
  const notifyWarning = (msg: string) => console.warn('⚠️', msg);
  return { notifySuccess, notifyError, notifyInfo, notifyWarning };
};
