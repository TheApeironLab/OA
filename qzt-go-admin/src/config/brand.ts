export const DEFAULT_SITE_NAME = '智启无界 OA'
export const BUNDLED_LOGO = '/brand/apeiron-mark.svg'

// Older deployments used the same mark from Apeiron's host. Keep the image
// source stable before and after the public site settings load.
const LEGACY_APEIRON_LOGO = 'https://apeiron.zhiqi.apeironlab.cn/logo/logo-mark.svg'

// Local databases may still return the earlier defaults before migration.
export function resolveSiteName(name?: string) {
  if (!name || name === 'OA' || name === '行简 OA') {
    return DEFAULT_SITE_NAME
  }
  return name
}

export function siteLogo(src?: string): string {
  return !src || src === LEGACY_APEIRON_LOGO ? BUNDLED_LOGO : src
}
