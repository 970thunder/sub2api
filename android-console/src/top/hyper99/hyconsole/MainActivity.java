package top.hyper99.hyconsole;

import android.app.*;
import android.content.*;
import android.content.res.Configuration;
import android.graphics.*;
import android.graphics.drawable.GradientDrawable;
import android.hardware.biometrics.*;
import android.os.*;
import android.text.InputType;
import android.view.*;
import android.widget.*;
import org.json.*;
import java.util.*;
import java.math.BigDecimal;
import java.util.concurrent.*;
import java.time.*;
import java.time.format.DateTimeFormatter;

public final class MainActivity extends Activity {
 private final ExecutorService io=Executors.newSingleThreadExecutor();
 private LinearLayout root,body,nav;
 private ScrollView scroll;
 private boolean unlocked,prompting,mask;
 private int section,days=1,page=1,seq,ink,muted,card,bg,accent;
 private String filter="";
 private final String[] tabs={"总览","账本","成本","消息","审计"};
 private final String[] labels={"今日","近 7 天","近 30 天"};
 private final int[] periods={1,7,30};
 private CancellationSignal prompt;
 private int dp(int v){return Math.round(v*getResources().getDisplayMetrics().density);}
 private GradientDrawable shape(int color,int r){GradientDrawable g=new GradientDrawable();g.setColor(color);g.setCornerRadius(dp(r));return g;}
 private LinearLayout box(LinearLayout parent,boolean row,int color,int pad){
  LinearLayout b=new LinearLayout(this);b.setOrientation(row?0:1);b.setGravity(Gravity.CENTER_VERTICAL);b.setPadding(dp(pad),dp(pad),dp(pad),dp(pad));
  if(color!=0)b.setBackground(shape(color,19));
  if(parent!=null){LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);lp.bottomMargin=dp(10);parent.addView(b,lp);}
  return b;
 }
 private TextView text(LinearLayout p,String s,int size,int color,boolean bold){
  TextView t=new TextView(this);t.setText(s);t.setTextSize(size);t.setTextColor(color);t.setPadding(0,dp(3),0,dp(3));
  if(bold)t.setTypeface(Typeface.DEFAULT_BOLD);p.addView(t,new LinearLayout.LayoutParams(-1,-2));return t;
 }
 private TextView action(LinearLayout p,String label,boolean primary,Runnable work){
  TextView t=text(p,label,14,primary?0xff102433:ink,true);t.setGravity(Gravity.CENTER);t.setBackground(shape(primary?0xff7be5bc:card,13));
  t.setMinHeight(dp(46));t.setClickable(true);t.setFocusable(true);t.setOnClickListener(v->work.run());
  if(p.getOrientation()==0){LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(0,-2,1);lp.setMargins(dp(2),0,dp(2),0);t.setLayoutParams(lp);}
  return t;
 }
 @Override public void onCreate(Bundle b){
  super.onCreate(b);
  getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
  getWindow().setDecorFitsSystemWindows(false);
  boolean dark=(getResources().getConfiguration().uiMode&Configuration.UI_MODE_NIGHT_MASK)==Configuration.UI_MODE_NIGHT_YES;
  ink=dark?0xfff0f5ff:0xff152438;muted=dark?0xffabbcd2:0xff546575;card=dark?0xff19283b:Color.WHITE;
  bg=dark?0xff0f1926:0xfff2f5f7;accent=dark?0xff80ebc4:0xff086454;
  root=box(null,false,0,0);root.setBackgroundColor(bg);
  root.setOnApplyWindowInsetsListener((v,i)->{Insets a=i.getInsets(WindowInsets.Type.systemBars()|WindowInsets.Type.displayCutout()|WindowInsets.Type.ime());v.setPadding(a.left+dp(14),a.top+dp(12),a.right+dp(14),a.bottom+dp(8));return i;});
  setContentView(root);
  if(!dark)getWindow().getInsetsController().setSystemBarsAppearance(24,24);
  scroll=new ScrollView(this);body=box(null,false,0,0);scroll.addView(body);root.addView(scroll,new LinearLayout.LayoutParams(-1,0,1));
  nav=box(root,true,0,0);
  mask=Data.prefs(this).getBoolean("mask",false);
  lock();
 }
 private void lock(){
  seq++;unlocked=false;body.removeAllViews();nav.removeAllViews();
  LinearLayout b=box(body,false,0xff14293c,24);
  text(b,"HYMODEL    /    CONSOLE",13,0xff7be5bc,true);
  text(b,"财务中心",32,Color.WHITE,true);
  text(b,"只读设备   ·   北京时间",14,0xffc7d9de,false);
  action(body,"验证身份并继续",true,this::authenticate);
  text(body,"使用本机指纹、人脸或系统锁屏凭证。请先为手机设置安全锁屏。",14,muted,false);
 }
 private void authenticate(){
  if(prompting)return;
  int flags=BiometricManager.Authenticators.BIOMETRIC_STRONG|BiometricManager.Authenticators.DEVICE_CREDENTIAL;
  if(getSystemService(BiometricManager.class).canAuthenticate(flags)!=BiometricManager.BIOMETRIC_SUCCESS){toast("请先设置系统安全锁屏");return;}
  prompting=true;prompt=new CancellationSignal();
  new BiometricPrompt.Builder(this).setTitle("解锁 HyModel 财务").setAllowedAuthenticators(flags).build()
   .authenticate(prompt,getMainExecutor(),new BiometricPrompt.AuthenticationCallback(){
    @Override public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result){
     prompting=false;if(isFinishing()||isDestroyed()||prompt.isCanceled())return;
     unlocked=true;if(Data.paired(MainActivity.this))load();else bindDevice();
    }
    @Override public void onAuthenticationError(int code,CharSequence reason){prompting=false;toast(reason.toString());}
   });
 }
 @Override protected void onStop(){super.onStop();if(!prompting)lock();}
 @Override protected void onDestroy(){if(prompt!=null)prompt.cancel();io.shutdownNow();super.onDestroy();}
 private void toast(String msg){Toast.makeText(this,msg,Toast.LENGTH_SHORT).show();}
 private void bindDevice(){
  body.removeAllViews();nav.removeAllViews();
  text(body,"连接你的财务中心",24,ink,true);
  text(body,"在 codex.hyper99.top 的「财务中心 → 设置 → 安卓只读设备」生成设备授权码。此处不接受登录密码。",15,muted,false);
  EditText input=new EditText(this);input.setHint("设备授权码");input.setHintTextColor(muted);input.setTextColor(ink);
  input.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_VARIATION_PASSWORD);
  input.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
  input.setSingleLine(true);body.addView(input);
  action(body,"验证并绑定",true,()->{
   String token=input.getText().toString().trim();input.setText("");
   if(!token.matches("[A-Za-z0-9_-]{43}")){toast("授权码格式不正确");return;}
   int ticket=++seq;
   io.execute(()->{try{
    JSONObject p=Data.get(token,"view=pulse");if(ticket!=seq||!unlocked)return;
    Data.pair(this,token,p.getLong("cursor"));
    runOnUiThread(()->{if(ticket==seq&&unlocked){load();if(Build.VERSION.SDK_INT>=33)requestPermissions(new String[]{"android.permission.POST_NOTIFICATIONS"},7);}});
   }catch(Exception e){runOnUiThread(()->toast(e instanceof SecurityException?"授权码无效或已撤销":"无法连接，请检查服务版本与网络"));}});
  });
 }
 private String amount(Object value,boolean cash){
  if(mask)return "••••";
  if(value==null||JSONObject.NULL.equals(value))return "—";
  try{BigDecimal n=new BigDecimal(value.toString());return cash?"¥"+n.setScale(2,java.math.RoundingMode.HALF_UP).toPlainString():n.stripTrailingZeros().toPlainString();}
  catch(Exception ignored){return "—";}
 }
 private String kind(String k){
  switch(k){
   case "redeem":return "兑换码";case "admin":return "管理员调整";case "online":return "在线充值";
   case "transfer":return "推广返利";case "refund":return "退款";case "signup":return "初始额度";
   case "failed":return "退款异常";case "alert":return "核对提醒";case "expense":return "支出";case "daily":return "经营日报";
   case "pending":return "待核";default:return k;
  }
 }
 private String stamp(String raw){
  try{return OffsetDateTime.parse(raw).atZoneSameInstant(ZoneId.of("Asia/Shanghai")).format(DateTimeFormatter.ofPattern("MM-dd HH:mm"));}catch(Exception e){return "";}
 }
 private void go(int n){section=n;page=1;filter="";load();}
 private void load(){
  if(!unlocked)return;
  int ticket=++seq;body.removeAllViews();nav.removeAllViews();scroll.scrollTo(0,0);
  for(int j=0;j<tabs.length;j++){final int i=j;action(nav,tabs[i],section==i,()->go(i));}
  text(body,"HYMODEL    /    "+Data.day(0),12,accent,true);
  text(body,"财务"+tabs[section],26,ink,true);
  LinearLayout top=box(body,true,0,0);
  for(int j=0;j<3;j++){final int i=j;action(top,labels[i],days==periods[i],()->{days=periods[i];page=1;load();});}
  LinearLayout buttons=box(body,true,0,0);
  action(buttons,"刷新",false,this::load);action(buttons,mask?"显示金额":"隐藏金额",false,()->{mask=!mask;Data.prefs(this).edit().putBoolean("mask",mask).apply();load();});
  action(buttons,"锁定",false,this::lock);
  final String query="start_date="+Data.day(days-1)+"&end_date="+Data.day(0)+"&page="+page+"&kind="+filter;
  final int which=section;
  if(which==1){
   LinearLayout types=box(body,true,0,0);
   for(String k:new String[]{"","redeem","admin","online","pending"})action(types,k.isEmpty()?"全部":kind(k),filter.equals(k),()->{filter=k;page=1;load();});
  }
  TextView hint=text(body,"正在同步…",14,muted,false);
  if(which==3){
   action(body,LiveService.running?"结束实时提醒":"开启 1 小时实时提醒",true,()->{
    if(LiveService.running)stopService(new Intent(this,LiveService.class));
    else if(!getSystemService(NotificationManager.class).areNotificationsEnabled()){startActivity(new Intent(android.provider.Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(android.provider.Settings.EXTRA_APP_PACKAGE,getPackageName()));return;}
    else startForegroundService(new Intent(this,LiveService.class));
    root.postDelayed(()->{if(ticket==seq)load();},600);
   });
   text(body,"实时模式每 15 秒同步。普通后台检查由系统调度，可能延迟。通知不显示金额。",13,muted,false);
  }
  if(which==4)action(body,"解除本机绑定",false,()->new AlertDialog.Builder(this).setMessage("清除本机授权？如需彻底失效，请同时在网页撤销。").setNegativeButton("取消",null).setPositiveButton("清除",(d,i)->{Data.forget(this);lock();}).show());
  io.execute(()->{
   try{
    String token=Data.token(this);
    JSONObject data=Data.get(token,query);
    JSONObject costs=which==2?Data.get(token,query+"&view=cost"):null;
    runOnUiThread(()->{if(ticket==seq&&unlocked){hint.setText("已同步  "+stamp(data.optString("as_of"))+" · 只读");render(data,costs);}});
    if(which==0)Data.sync(this);
   }catch(Exception e){
    runOnUiThread(()->{if(ticket!=seq||!unlocked)return;
     if(e instanceof SecurityException){Data.forget(this);bindDevice();toast("授权失效，请重新绑定");}
     else hint.setText("未能同步，点击刷新重试。未显示旧数据。");});
   }
  });
 }
 private void tile(String title,String value,String sub){
  LinearLayout b=box(body,false,card,15);text(b,title,14,muted,false);text(b,value,19,ink,true);if(!sub.isEmpty())text(b,sub,13,muted,false);
 }
 private void render(JSONObject b,JSONObject cost){
  if(section==0){
   LinearLayout hero=box(body,false,0xff112838,21);text(hero,"人民币净流入",15,0xffb4d7d2,false);
   text(hero,amount(b.opt("net"),true),34,Color.WHITE,true);
   text(hero,"已登记收款减退款与支出",13,0xff99bfd0,false);
   if(!mask)hero.addView(new Bars(b.optJSONArray("series")),new LinearLayout.LayoutParams(-1,dp(78)));
   tile("收款  /  支出  /  退款",amount(b.opt("received"),true)+"  /  "+amount(b.opt("expenses"),true)+"  /  "+amount(b.opt("refunds"),true),"按实际登记日统计");
   tile("待核 "+b.optInt("unconfirmed")+" 笔",amount(b.opt("pending"),false)+" 额度","兑换码 1:1 参考 "+amount(b.opt("estimated"),true)+"，不计现金");
   tile("共发放额度",amount(b.opt("issued"),false),"含赠送和返利");
   if(b.optInt("refund_unknown")>0)text(body,"另有历史退款金额待核查",14,muted,false);
   JSONArray a=b.optJSONArray("groups");for(int i=0;a!=null&&i<a.length();i++){JSONObject x=a.optJSONObject(i);text(body,kind(x.optString("kind"))+" · "+x.optInt("n")+" 笔     "+amount(x.opt("credits"),false),15,ink,false);}
   return;
  }
  if(section==2&&cost!=null){
   if(cost.optBoolean("overflow")){text(body,"组合过多，请缩小时间范围",14,muted,false);return;}
   tile("可比消费  /  估算成本",amount(cost.opt("charged"),false)+"  /  "+amount(cost.opt("cost"),false),"待核 "+cost.optLong("unchecked")+" 次 · 按次或图片 "+cost.optLong("fixed")+" 次");
   JSONObject rates=b.optJSONObject("rates");
   if(rates!=null&&!rates.isNull("credit")&&!rates.isNull("cost")&&!cost.isNull("charged")){
    tile("估算毛利",amount(cost.optDouble("charged")*rates.optDouble("credit")-cost.optDouble("cost")*rates.optDouble("cost"),true),"当前折算率，未对上游账单");
   }
   text(body,"普通用户余额消费 · 最多 200 组。固定价为站内参考。",13,muted,false);
  }
  JSONArray rows=section==2?cost.optJSONArray("rows"):b.optJSONArray(section==3?"alerts":section==4?"audit":"rows");
  if(rows==null||rows.length()==0){text(body,"当前没有记录",15,muted,false);return;}
  for(int i=0;i<rows.length();i++){
   JSONObject x=rows.optJSONObject(i);
   if(section==2)tile(x.isNull("host")?"上游未知":x.optString("host"),x.optString("model"),"消费 "+amount(x.opt("charged"),false)+" · 成本 "+amount(x.opt("cost"),false));
   else if(section==4)tile(stamp(x.optString("created_at"))+" · 管理员 #"+x.optLong("actor"),x.optString("action"),mask?"已隐藏":x.optString("detail"));
   else tile(stamp(x.optString("occurred"))+"  "+kind(x.optString("kind"))+" #"+x.optLong("id"),
    x.isNull("summary")?amount(x.opt("credits"),false)+" 额度"+(x.isNull("cash")?"":"  ·  "+x.optString("currency")+" "+amount(x.opt("cash"),false)):(mask?"已隐藏":x.optString("summary")),
    (x.isNull("user_id")?"":"用户 #"+x.optLong("user_id"))+(x.optBoolean("pending")?"   待核":"")+(x.isNull("actor")?"":"   操作人 #"+x.optLong("actor"))+(x.isNull("ref")?"":"   关联 #"+x.optLong("ref")));
  }
  if(section==1){
   LinearLayout pages=box(body,true,0,0);
   if(page>1)action(pages,"上一页",false,()->{page--;load();});
   if(page*50<b.optInt("total"))action(pages,"下一页",false,()->{page++;load();});
  }
 }
 final class Bars extends View {
  final JSONArray series;final Paint brush=new Paint(1);
  Bars(JSONArray s){super(MainActivity.this);series=s;setContentDescription("每日净流入");}
  @Override protected void onDraw(Canvas c){
   if(series==null||series.length()==0)return;
   double max=1;
   for(int i=0;i<series.length();i++)max=Math.max(max,Math.abs(series.optJSONObject(i).optDouble("net")));
   float w=(float)getWidth()/series.length();
   for(int i=0;i<series.length();i++){
    double v=series.optJSONObject(i).optDouble("net");brush.setColor(v<0?0xffff9369:0xff78e6c6);
    float h=(float)Math.max(dp(2),(getHeight()-dp(8))*Math.abs(v)/max);
    c.drawRoundRect(w*i+2,getHeight()-h,w*(i+1)-2,getHeight(),4,4,brush);
   }
  }
 }
}
