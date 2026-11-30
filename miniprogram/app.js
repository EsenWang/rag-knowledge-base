App({
  onLaunch() {
    const settings = wx.getStorageSync("domus_settings");
    if (!settings) {
      wx.setStorageSync("domus_settings", {
        baseUrl: "http://localhost:8080",
        apiKey: "",
        selectedKnowledgeBaseId: "",
        locale: "zh"
      });
    }
  }
});
