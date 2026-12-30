import { mount } from 'svelte';
import './style.css';
import App from './App.svelte';
import { applyCachedLanguage } from './lib/i18n.svelte';
import { applyCachedFont, applyCachedTheme } from './lib/theme';

// 設定(DB)を読み込む前に、前回のテーマカラー・フォント・言語を適用する。既定値が一瞬見えるのを防ぐ。
applyCachedTheme();
applyCachedFont();
applyCachedLanguage();

const target = document.getElementById('app');
if (!target) throw new Error('#app not found');

const app = mount(App, { target });

export default app;
