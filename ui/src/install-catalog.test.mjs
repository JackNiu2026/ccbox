import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { translate, setMessages } from "./message-catalog.mjs";

for (const lang of ["en","zh-TW"]) {
  test("first install and recovery messages in " + lang, () => {
    const catalog = JSON.parse(readFileSync(new URL("./locales/" + lang + ".json", import.meta.url)));
    setMessages(catalog);
    try {
      const missing = [];
      for (const file of ["initialization-storage","initialization","proxy-yaml-input","control-center","proxy-settings","screen-translation","guest-system-picker","first-install-card","account","service-center"]) {
        const source = readFileSync(new URL("./" + file + ".jsx", import.meta.url),"utf8");
        for (const [,key] of source.matchAll(/\btr\("([^"\n]*[\u4e00-\u9fff][^"\n]*)"\)/g)) {
          if (!catalog[key]) missing.push(key);
        }
      }
      assert.deepEqual(missing, []);
      for (const key of ["正在校验内置系统镜像。完成后将自动进入网络配置。","镜像准备失败，请按下方提示处理后继续安装。","重新选择文件夹","保存并继续","完成设置"]) {
        assert.notEqual(translate(key), key);
      }
    } finally { setMessages({}); }
  });
}