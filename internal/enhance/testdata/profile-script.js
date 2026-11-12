// 配置级脚本：后执行，应覆盖全局脚本的顺序标记。
function main(config, profileName) {
  config["profile-script"] = profileName;
  config["script-order"] = "profile";
  return config;
}
