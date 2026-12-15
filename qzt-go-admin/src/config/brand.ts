export const DEFAULT_SITE_NAME = 'OA'
export const BUNDLED_LOGO = '/brand/apeiron-mark.svg'

// Older deployments used the same mark from Apeiron's host. Keep the image
// source stable before and after the public site settings load.
const LEGACY_APEIRON_LOGO = 'https://apeiron.zhiqi.apeironlab.cn/logo/logo-mark.svg'

export function siteLogo(src?: string): string {
  return !src || src === LEGACY_APEIRON_LOGO ? BUNDLED_LOGO : src
}
