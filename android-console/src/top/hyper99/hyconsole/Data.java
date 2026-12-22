package top.hyper99.hyconsole;

import android.app.*;
import android.app.job.*;
import android.content.*;
import android.security.keystore.*;
import android.util.Base64;
import org.json.JSONObject;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.security.*;
import java.text.SimpleDateFormat;
import java.util.*;
import javax.crypto.*;
import javax.crypto.spec.GCMParameterSpec;
import javax.net.ssl.HttpsURLConnection;

final class Data {
 static final String HOST="https://codex.hyper99.top/api/v1/finance/mobile";
 static final String ALIAS="hyconsole-device";
 static SharedPreferences prefs(Context c){return c.getSharedPreferences("hyconsole",0);}
 static boolean paired(Context c){return prefs(c).contains("access");}
 static SecretKey key() throws Exception {
  KeyStore ks=KeyStore.getInstance("AndroidKeyStore");ks.load(null);
  if(ks.containsAlias(ALIAS)) return (SecretKey)ks.getKey(ALIAS,null);
  KeyGenerator gen=KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES,"AndroidKeyStore");
  gen.init(new KeyGenParameterSpec.Builder(ALIAS,KeyProperties.PURPOSE_ENCRYPT|KeyProperties.PURPOSE_DECRYPT)
    .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
  return gen.generateKey();
 }
 static synchronized void pair(Context c,String token,long cursor) throws Exception {
  Cipher cipher=Cipher.getInstance("AES/GCM/NoPadding");cipher.init(Cipher.ENCRYPT_MODE,key());
  byte[] enc=cipher.doFinal(token.getBytes(StandardCharsets.UTF_8));
  if(!prefs(c).edit().putString("access",Base64.encodeToString(enc,2)).putString("iv",Base64.encodeToString(cipher.getIV(),2)).putLong("cursor",cursor).commit())throw new IOException();
  JobScheduler js=c.getSystemService(JobScheduler.class);
  js.schedule(new JobInfo.Builder(731,new ComponentName(c,SyncJob.class)).setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY).setPeriodic(15*60000L).setPersisted(true).build());
 }
 static synchronized void forget(Context c){
  c.stopService(new Intent(c,LiveService.class));
  c.getSystemService(JobScheduler.class).cancel(731);
  prefs(c).edit().clear().commit();
  try{KeyStore ks=KeyStore.getInstance("AndroidKeyStore");ks.load(null);ks.deleteEntry(ALIAS);}catch(Exception ignored){}
  SummaryWidget.refresh(c);
 }
 static synchronized String token(Context c)throws Exception{
  if(!paired(c))throw new SecurityException();
  Cipher cipher=Cipher.getInstance("AES/GCM/NoPadding");
  cipher.init(Cipher.DECRYPT_MODE,key(),new GCMParameterSpec(128,Base64.decode(prefs(c).getString("iv",""),2)));
  return new String(cipher.doFinal(Base64.decode(prefs(c).getString("access",""),2)),StandardCharsets.UTF_8);
 }
 static String day(int ago){
  SimpleDateFormat fmt=new SimpleDateFormat("yyyy-MM-dd",Locale.ROOT);
  fmt.setTimeZone(TimeZone.getTimeZone("Asia/Shanghai"));return fmt.format(new Date(System.currentTimeMillis()-ago*86400000L));
 }
 static JSONObject get(String token,String query)throws Exception{
  if(!token.matches("[A-Za-z0-9_-]{43}"))throw new SecurityException();
  HttpsURLConnection cn=(HttpsURLConnection)new URL(HOST+"?"+query).openConnection();
  cn.setConnectTimeout(6000);cn.setReadTimeout(18000);cn.setUseCaches(false);cn.setInstanceFollowRedirects(false);
  cn.setRequestProperty("Authorization","Bearer "+token);
  try{
   int status=cn.getResponseCode();
   if(status==401||status==403)throw new SecurityException();
   if(status!=200)throw new IOException();
   try(InputStream in=cn.getInputStream();ByteArrayOutputStream out=new ByteArrayOutputStream()){
    byte[] b=new byte[8192];int n;
    while((n=in.read(b))!=-1){if(out.size()+n>3000000)throw new IOException();out.write(b,0,n);}
    JSONObject response=new JSONObject(new String(out.toByteArray(),StandardCharsets.UTF_8));
    if(response.getInt("code")!=0)throw new IOException();
    return response.getJSONObject("data");
   }
  }finally{cn.disconnect();}
 }
 static PendingIntent open(Context c){return PendingIntent.getActivity(c,0,new Intent(c,MainActivity.class).setFlags(Intent.FLAG_ACTIVITY_NEW_TASK|Intent.FLAG_ACTIVITY_CLEAR_TOP),PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_UPDATE_CURRENT);}
 static Notification notice(Context c,boolean live){
  String channel=live?"hy-live":"hy-ledger";
  NotificationManager nm=c.getSystemService(NotificationManager.class);
  nm.createNotificationChannel(new NotificationChannel(channel,live?"实时同步":"财务变动",live?NotificationManager.IMPORTANCE_LOW:NotificationManager.IMPORTANCE_DEFAULT));
  return new Notification.Builder(c,channel).setSmallIcon(R.drawable.status).setContentTitle("HyModel 财务")
   .setContentText(live?"正在同步新流水，最长 1 小时":"有新的财务记录，解锁后查看").setContentIntent(open(c))
   .setVisibility(Notification.VISIBILITY_SECRET).setOngoing(live).setAutoCancel(!live).build();
 }
 static void sync(Context c)throws Exception{
  String t=token(c);
  JSONObject pulse;
  try{pulse=get(t,"view=pulse");}catch(SecurityException ex){synchronized(Data.class){if(paired(c)&&t.equals(token(c)))forget(c);}throw ex;}
  synchronized(Data.class){
   if(!paired(c)||!t.equals(token(c)))return;
   long cursor=pulse.getLong("cursor"),before=prefs(c).getLong("cursor",-1);
   if(cursor<before)return;
   prefs(c).edit().putLong("cursor",cursor).putInt("pending",pulse.getInt("pending")).putLong("updated",System.currentTimeMillis()).apply();
   SummaryWidget.refresh(c);
   if(before>=0&&cursor>before&&c.getSystemService(NotificationManager.class).areNotificationsEnabled()){
    c.getSystemService(NotificationManager.class).notify(732,notice(c,false));
   }
  }
 }
}
