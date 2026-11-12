// 全局脚本：写入可观察字段与顺序标记。
function main(config, profileName) {
  config["global-script"] = profileName;
  config["script-order"] = "global";
  return config;
}
