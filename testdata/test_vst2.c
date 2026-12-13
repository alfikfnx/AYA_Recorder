/* Original minimal stereo gain fixture for AYA Recorder tests, no SDK dependency. */
typedef long long iptr;
typedef int i32;
int _fltused;
typedef struct Effect Effect;
typedef iptr (*Dispatch)(Effect*,i32,i32,iptr,void*,float);
typedef void (*Process)(Effect*,float**,float**,i32);
typedef void (*Set)(Effect*,i32,float);
typedef float (*Get)(Effect*,i32);
struct Effect { i32 magic; Dispatch dispatcher; Process oldProcess; Set set; Get get; i32 programs,params,inputs,outputs,flags; iptr reserved1,reserved2; i32 delay,realQual,offQual; float ratio; void* object; void* user; i32 id,version; Process replacing,doubleReplacing; char future[56]; };
static float gain=0.5f;
static float samplerate;
static i32 blocksize;
static iptr dispatch(Effect* e,i32 op,i32 idx,iptr value,void* ptr,float opt){
 char* p=(char*)ptr;
 if(op==10) samplerate=opt;
 if(op==11) blocksize=(i32)value;
 if(op==8&&p){p[0]='G';p[1]='a';p[2]='i';p[3]='n';p[4]=0;}
 return 0;
}
static void set(Effect* e,i32 i,float value){gain=value;}
static float get(Effect* e,i32 i){return gain;}
static void process(Effect* e,float** in,float** out,i32 n){
 for(i32 i=0;i<n;i++)for(i32 c=0;c<2;c++)out[c][i]=in[c][i]*(samplerate==48000.f&&blocksize>=n?gain:0.f);
}
static Effect fx={0x56737450,dispatch,0,set,get,1,1,2,2,16,0,0,0,0,0,1.0f,0,0,0x41594154,1,process,0,{0}};
__declspec(dllexport) Effect* VSTPluginMain(Dispatch host){if(!host||host(0,1,0,0,0,0)<2400)return 0;gain=0.5f;return &fx;}
