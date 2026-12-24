import { show } from '../i18n/showcase';
import { homeFocus } from '../i18n/home-focus';
import { ccboxCopy, type CCBoxLocale } from '../i18n/ccbox';
import { homeHero, homeUi } from '../i18n/home-hero';
import { homeStory } from '../i18n/home-story';
import { platformsFor, published } from './release';
import { editionCatalog } from './edition-catalog';

// The user guide is written in Chinese; other languages say so in the label.
const guideLabels: Record<CCBoxLocale, string> = {
  zh: '使用文档', 'zh-TW': '使用文件 · 中文', en: 'User guide · Chinese',
};

export const pathFor = (code: CCBoxLocale) => `${import.meta.env.BASE_URL}${code === 'zh' ? '' : `${code}/`}`;
export const docHref = (slug: string) => `${import.meta.env.BASE_URL}docs/${slug === 'index' ? '' : `${slug}/`}`;

/** Everything a homepage section needs for one locale. */
export function homeContext(locale: CCBoxLocale) {
  const base = import.meta.env.BASE_URL;
  const copy = ccboxCopy[locale];
  const editions = editionCatalog(published);
  // Manual releases may be newer than the desktop notification channel.
  const available = editions && Object.values(editions.packages).some(pair => pair.full || pair.lite);
  const listedOnly = Boolean(available && !published.editions);
  const platforms = platformsFor(locale, copy.unsignedLabel, base).filter(platform =>
    !listedOnly || editions?.packages[platform.name]?.lite || editions?.packages[platform.name]?.full);
  const story = homeStory[locale];
  return {
    locale, base, copy, published, editions, available, show: show[locale],
    hero: homeHero[locale],
    ui: homeUi[locale],
    story,
    focus: homeFocus[locale],
    guideLabel: guideLabels[locale],
    platforms, listedOnly,
  };
}

export type HomeContext = ReturnType<typeof homeContext>;
